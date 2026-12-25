package httpadapter_test

// EV-200 review vong 1: cac phat hien cua Challenge (Sonnet) va Correctness/Security reviewer.

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/eventflow/eventflow/libs/go/idem"
	gatewayadapter "github.com/eventflow/eventflow/services/payment/internal/adapter/gateway"
	httpadapter "github.com/eventflow/eventflow/services/payment/internal/adapter/http"
	"github.com/eventflow/eventflow/services/payment/internal/adapter/postgres"
	"github.com/eventflow/eventflow/services/payment/internal/app"
	"github.com/eventflow/eventflow/services/payment/internal/domain"
)

// r1Store la idem.Store toi gian trong bo nho, cung ngu nghia voi store that (khoa theo key+endpoint, so hash).
type r1Store struct {
	mu   sync.Mutex
	seq  int
	rows map[[2]string]*r1Row
}

type r1Row struct {
	hash, token string
	done        bool
	res         idem.Response
}

func (s *r1Store) Begin(_ context.Context, req idem.Request, _, _ time.Duration) (idem.Outcome, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	k := [2]string{req.Key, req.Endpoint}
	row, ok := s.rows[k]
	if !ok {
		s.seq++
		s.rows[k] = &r1Row{hash: req.Hash, token: strconv.Itoa(s.seq)}
		return idem.Outcome{State: idem.Acquired, Token: strconv.Itoa(s.seq)}, nil
	}
	switch {
	case row.hash != req.Hash:
		return idem.Outcome{State: idem.Mismatch}, nil
	case !row.done:
		return idem.Outcome{State: idem.InProgress}, nil
	}
	return idem.Outcome{State: idem.Replay, Response: row.res}, nil
}

func (s *r1Store) Complete(_ context.Context, req idem.Request, token string, res idem.Response) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if row := s.rows[[2]string{req.Key, req.Endpoint}]; row != nil && row.token == token {
		row.done, row.res = true, res
	}
	return nil
}

func (s *r1Store) Abandon(_ context.Context, req idem.Request, token string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	k := [2]string{req.Key, req.Endpoint}
	if row := s.rows[k]; row != nil && row.token == token {
		delete(s.rows, k)
	}
	return nil
}

// Challenge muc 1: phat lai Idempotency-Key cua A khong duoc tra response cua A cho nguoi khac / nguoi an danh.
func TestEV200_R1_IdempotencyReplay_DoesNotBypassOwnershipOrAuth(t *testing.T) {
	repo := postgres.NewMemoryRepository()
	registry := gatewayadapter.NewRegistry(domain.ProviderSandbox, []string{"sandbox"})
	registry.Register(gatewayadapter.NewSandboxGateway(gatewayadapter.SandboxModeSuccess))
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	h := httpadapter.NewHandler(app.NewInitiatePaymentUseCase(repo, registry, ev200Clock{}, ev200IDGen{}, log), nil, nil,
		app.NewProcessWebhookUseCase(repo, registry, ev200Clock{}, log), log)
	mux := http.NewServeMux()
	h.Routes(mux, httpadapter.IdempotencyMiddleware(&r1Store{rows: map[[2]string]*r1Row{}}, log)) // giong main.go
	ev200SeedOrder(repo, "o-idem", "HELD", ev200BuyerA)

	do := func(identity string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", "/v1/events/ev-1/payments",
			strings.NewReader(`{"order_id":"o-idem","amount":50000000,"method":"sandbox"}`))
		r.Header.Set("Idempotency-Key", "key-12345")
		if identity != "" {
			r.Header.Set("X-Identity-Id", identity)
			r.Header.Set("X-Identity-Role", "buyer")
		}
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		return w
	}
	a := do(ev200BuyerA)
	if a.Code != http.StatusOK {
		t.Fatalf("chu don: mong 200, nhan %d %s", a.Code, a.Body.String())
	}
	if b := do(ev200BuyerB); b.Code == http.StatusOK || strings.Contains(b.Body.String(), "payment_id") {
		t.Errorf("AC-6: nguoi khac phat lai key cua A khong duoc nhan response cua A, nhan %d %s", b.Code, b.Body.String())
	}
	if c := do(""); c.Code != http.StatusUnauthorized {
		t.Errorf("AC-7: an danh phat lai key cua A phai 401, nhan %d %s", c.Code, c.Body.String())
	}
}

// Challenge muc 2: so tien gui dang so JSON lon trong body khong duoc bi doi thanh "5e+07".
func TestEV200_R1_Webhook_JSONNumberAmount_Accepted(t *testing.T) {
	mux, repo := ev200Server(t)
	ev200SeedOrder(repo, "o-json", "HELD", ev200BuyerA)
	q := fmt.Sprintf("?provider_txn_id=txn-j&order_id=o-json&status=SUCCESS&timestamp=%s", ev200Now.Format(time.RFC3339))
	req := httptest.NewRequest("POST", "/v1/payments/webhook/sandbox"+q, bytes.NewBufferString(`{"amount": 50000000}`))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("mong 200, nhan %d %s", w.Code, w.Body.String())
	}
}

// Review F4: phan hoi 409 cho nguoi goi webhook khong duoc lo trang thai noi bo cua don.
func TestEV200_R1_Webhook409_DoesNotLeakOrderStatus(t *testing.T) {
	mux, repo := ev200Server(t)
	ev200SeedOrder(repo, "o-cancel", "CANCELLED", ev200BuyerA)
	w := ev200Webhook(mux, "o-cancel", "SUCCESS", "50000000")
	if w.Code != http.StatusConflict {
		t.Fatalf("mong 409, nhan %d", w.Code)
	}
	if strings.Contains(w.Body.String(), "CANCELLED") {
		t.Errorf("409 lo trang thai don: %s", w.Body.String())
	}
}
