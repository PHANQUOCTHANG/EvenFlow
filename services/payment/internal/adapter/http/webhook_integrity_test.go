package httpadapter_test

// EV-200 - HTTP: AC-1/3 (422), AC-4/4b (200 already_processed, 409), AC-6 (404), AC-7 (401).
//
// Gia dinh giao dien (implementer phai tuan theo):
//   - handleWebhook: ErrAmountMismatch -> 422, ErrOrderNotHeld -> 409 (problem+json), khong con 500.
//   - initiatePayment doc danh tinh bang authx.PrincipalFromHeaders(r.Header) (X-Identity-Id UUID +
//     X-Identity-Role hop le); khong hop le/thieu -> 401 TRUOC khi doc body, initiator khong duoc goi;
//     hop le -> app.InitiatePaymentInput.IdentityID == principal.ID.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	gatewayadapter "github.com/eventflow/eventflow/services/payment/internal/adapter/gateway"
	httpadapter "github.com/eventflow/eventflow/services/payment/internal/adapter/http"
	"github.com/eventflow/eventflow/services/payment/internal/adapter/postgres"
	"github.com/eventflow/eventflow/services/payment/internal/app"
	"github.com/eventflow/eventflow/services/payment/internal/domain"
)

const (
	ev200Total  int64 = 50_000_000
	ev200BuyerA       = "11111111-1111-4111-8111-111111111111"
	ev200BuyerB       = "22222222-2222-4222-8222-222222222222"
)

var ev200Now = time.Now().UTC()

type ev200Clock struct{}

func (ev200Clock) Now() time.Time { return ev200Now }

type ev200IDGen struct{}

func (ev200IDGen) NewID() string { return "33333333-3333-4333-8333-333333333333" }

// ev200Server noi handler voi use case that + MemoryRepository.
func ev200Server(t *testing.T) (*http.ServeMux, *postgres.MemoryRepository) {
	t.Helper()
	repo := postgres.NewMemoryRepository()
	registry := gatewayadapter.NewRegistry(domain.ProviderSandbox, []string{"sandbox"})
	registry.Register(gatewayadapter.NewSandboxGateway(gatewayadapter.SandboxModeSuccess))
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	h := httpadapter.NewHandler(
		app.NewInitiatePaymentUseCase(repo, registry, ev200Clock{}, ev200IDGen{}, log),
		nil, nil,
		app.NewProcessWebhookUseCase(repo, registry, ev200Clock{}, log),
		log,
	)
	mux := http.NewServeMux()
	h.Routes(mux, func(next http.Handler) http.Handler { return next })
	return mux, repo
}

func ev200SeedOrder(repo *postgres.MemoryRepository, id, status, owner string) {
	repo.SeedOrder(domain.OrderView{
		ID: id, EventID: "ev-1", IdentityID: owner, Status: status, TotalCents: ev200Total, Currency: "VND",
		ExpiresAt: ev200Now.Add(10 * time.Minute), CreatedAt: ev200Now.Add(-time.Minute),
	})
}

func ev200Webhook(mux *http.ServeMux, orderID, status, amount string) *httptest.ResponseRecorder {
	q := fmt.Sprintf("?provider_txn_id=txn-%s&order_id=%s&status=%s&timestamp=%s",
		orderID, orderID, status, ev200Now.Format(time.RFC3339))
	if amount != "" {
		q += "&amount=" + amount
	}
	req := httptest.NewRequest("GET", "/v1/payments/webhook/sandbox"+q, nil)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	return w
}

// ---- Webhook voi mock processor: anh xa loi -> ma HTTP ----

func ev200MockWebhookCode(t *testing.T, err error) int {
	t.Helper()
	proc := &mockProcessor{fn: func(context.Context, app.ProcessWebhookInput) (domain.WebhookProcessResult, error) {
		return domain.WebhookProcessResult{}, err
	}}
	mux := setupTestServer(nil, nil, nil, proc)
	req := httptest.NewRequest("POST", "/v1/payments/webhook/sandbox", bytes.NewReader([]byte(`{"order_id":"o"}`)))
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	return w.Code
}

func TestEV200_AC1_Handler_Webhook_AmountMismatch_422(t *testing.T) {
	wrapped := fmt.Errorf("%w: don yeu cau 50000000 nhung nhan 1", domain.ErrAmountMismatch)
	if code := ev200MockWebhookCode(t, wrapped); code != http.StatusUnprocessableEntity {
		t.Errorf("AC-1: ErrAmountMismatch phai -> 422, nhan %d", code)
	}
}

func TestEV200_AC4b_Handler_Webhook_OrderNotHeld_409(t *testing.T) {
	wrapped := fmt.Errorf("%w: don hang o trang thai CANCELLED", domain.ErrOrderNotHeld)
	if code := ev200MockWebhookCode(t, wrapped); code != http.StatusConflict {
		t.Errorf("AC-4b: ErrOrderNotHeld phai -> 409, nhan %d", code)
	}
}

// Regression guard: ErrOrderNotFound van 404, loi la van 500.
func TestEV200_Handler_Webhook_ExistingMappings_Unchanged(t *testing.T) {
	if code := ev200MockWebhookCode(t, domain.ErrOrderNotFound); code != http.StatusNotFound {
		t.Errorf("ErrOrderNotFound phai 404, nhan %d", code)
	}
	if code := ev200MockWebhookCode(t, errors.New("db down")); code != http.StatusInternalServerError {
		t.Errorf("loi la phai 500, nhan %d", code)
	}
}

// ---- Webhook end-to-end (use case that + memory repo) ----

func TestEV200_AC1_AC3_Handler_Webhook_WrongOrMissingAmount_422(t *testing.T) {
	for name, amount := range map[string]string{"wrong_amount_1": "1", "missing_amount": ""} {
		amount := amount
		t.Run(name, func(t *testing.T) {
			mux, repo := ev200Server(t)
			ev200SeedOrder(repo, "ord-422", "PAYMENT_PENDING", ev200BuyerA)
			w := ev200Webhook(mux, "ord-422", "SUCCESS", amount)
			if w.Code != http.StatusUnprocessableEntity {
				t.Fatalf("AC-1/3: mong 422, nhan %d: %s", w.Code, w.Body.String())
			}
			ord, _ := repo.GetOrder(context.Background(), "ord-422")
			if ord.Status != "PAYMENT_PENDING" {
				t.Errorf("don phai giu PAYMENT_PENDING, nhan %s", ord.Status)
			}
		})
	}
}

// AC-2 regression guard.
func TestEV200_AC2_Handler_Webhook_CorrectAmount_200Paid(t *testing.T) {
	mux, repo := ev200Server(t)
	ev200SeedOrder(repo, "ord-ok", "PAYMENT_PENDING", ev200BuyerA)
	w := ev200Webhook(mux, "ord-ok", "SUCCESS", "50000000")
	if w.Code != http.StatusOK {
		t.Fatalf("AC-2: mong 200, nhan %d: %s", w.Code, w.Body.String())
	}
	ord, _ := repo.GetOrder(context.Background(), "ord-ok")
	if ord.Status != "PAID" {
		t.Errorf("AC-2: mong PAID, nhan %s", ord.Status)
	}
}

func TestEV200_AC4_Handler_Webhook_FailedAfterSucceeded_200AlreadyProcessed(t *testing.T) {
	mux, repo := ev200Server(t)
	ev200SeedOrder(repo, "ord-seq", "PAYMENT_PENDING", ev200BuyerA)
	repo.SeedPayment(domain.Payment{
		ID: "pay-seq", OrderID: "ord-seq", Provider: domain.ProviderSandbox, ProviderTxnID: "txn-ord-seq",
		AmountCents: ev200Total, Currency: "VND", Status: domain.StatusPending,
	})
	if w := ev200Webhook(mux, "ord-seq", "SUCCESS", "50000000"); w.Code != http.StatusOK {
		t.Fatalf("buoc SUCCESS: mong 200, nhan %d: %s", w.Code, w.Body.String())
	}
	w := ev200Webhook(mux, "ord-seq", "FAILED", "")
	if w.Code != http.StatusOK {
		t.Fatalf("AC-4: FAILED sau SUCCEEDED mong 200, nhan %d: %s", w.Code, w.Body.String())
	}
	var resp httpadapter.WebhookResponse
	_ = json.Unmarshal(w.Body.Bytes(), &resp)
	if !resp.AlreadyProcessed {
		t.Errorf("AC-4: mong already_processed=true, body=%s", w.Body.String())
	}
	pay, _ := repo.GetPayment(context.Background(), "pay-seq")
	if pay.Status != domain.StatusSucceeded {
		t.Errorf("AC-4: payment phai giu SUCCEEDED, nhan %s", pay.Status)
	}
	// DEF-EXP-003: SUCCESS lai sau do phai 200 (khong 500).
	if w := ev200Webhook(mux, "ord-seq", "SUCCESS", "50000000"); w.Code != http.StatusOK {
		t.Errorf("DEF-EXP-003: SUCCESS lap lai mong 200, nhan %d", w.Code)
	}
}

func TestEV200_AC4b_Handler_Webhook_SuccessOnPaidOrIssued_200AlreadyProcessed(t *testing.T) {
	for _, tc := range []struct{ status, amount string }{
		{"PAID", "1"}, {"PAID", "50000000"}, {"ISSUED", "1"}, {"ISSUED", "50000000"},
	} {
		tc := tc
		t.Run(tc.status+"_amount_"+tc.amount, func(t *testing.T) {
			mux, repo := ev200Server(t)
			ev200SeedOrder(repo, "ord-done", tc.status, ev200BuyerA)
			w := ev200Webhook(mux, "ord-done", "SUCCESS", tc.amount)
			if w.Code != http.StatusOK {
				t.Fatalf("AC-4b: mong 200, nhan %d: %s", w.Code, w.Body.String())
			}
			var resp httpadapter.WebhookResponse
			_ = json.Unmarshal(w.Body.Bytes(), &resp)
			if !resp.AlreadyProcessed {
				t.Errorf("AC-4b: mong already_processed=true, body=%s", w.Body.String())
			}
			ord, _ := repo.GetOrder(context.Background(), "ord-done")
			if ord.Status != tc.status {
				t.Errorf("don phai giu %s, nhan %s", tc.status, ord.Status)
			}
		})
	}
}

func TestEV200_AC4b_Handler_Webhook_SuccessOnCancelledOrder_409(t *testing.T) {
	mux, repo := ev200Server(t)
	ev200SeedOrder(repo, "ord-cx", "CANCELLED", ev200BuyerA)
	w := ev200Webhook(mux, "ord-cx", "SUCCESS", "50000000")
	if w.Code != http.StatusConflict {
		t.Fatalf("AC-4b: SUCCESS tren don CANCELLED mong 409, nhan %d: %s", w.Code, w.Body.String())
	}
}

// ---- Initiate: 401 / identity / 404 ----

func ev200InitiateReq(orderID string, headers map[string]string) *http.Request {
	body, _ := json.Marshal(httpadapter.InitiatePaymentRequest{
		OrderID: orderID, HoldID: "hold-1", Amount: ev200Total, Method: "sandbox", ReturnURL: "/checkout/ev-1/result",
	})
	req := httptest.NewRequest("POST", "/v1/events/ev-1/payments", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	return req
}

func TestEV200_AC7_Handler_Initiate_NoIdentity_401(t *testing.T) {
	cases := map[string]map[string]string{
		"no_headers":       {},
		"id_not_uuid":      {"X-Identity-Id": "usr-1", "X-Identity-Role": "buyer"},
		"missing_role":     {"X-Identity-Id": ev200BuyerA},
		"legacy_x_user_id": {"X-User-Id": ev200BuyerA},
	}
	for name, hdr := range cases {
		hdr := hdr
		t.Run(name, func(t *testing.T) {
			called := false
			initiator := &mockInitiator{fn: func(context.Context, app.InitiatePaymentInput) (app.InitiatePaymentOutput, error) {
				called = true
				return app.InitiatePaymentOutput{PaymentID: "p"}, nil
			}}
			mux := setupTestServer(initiator, nil, nil)
			w := httptest.NewRecorder()
			mux.ServeHTTP(w, ev200InitiateReq("ord-1", hdr))
			if w.Code != http.StatusUnauthorized {
				t.Errorf("AC-7: mong 401, nhan %d: %s", w.Code, w.Body.String())
			}
			if called {
				t.Errorf("AC-7: initiator khong duoc goi khi thieu danh tinh")
			}
		})
	}
}

func TestEV200_AC6_Handler_Initiate_PassesIdentityToUseCase(t *testing.T) {
	var got string
	initiator := &mockInitiator{fn: func(_ context.Context, in app.InitiatePaymentInput) (app.InitiatePaymentOutput, error) {
		got = in.IdentityID
		return app.InitiatePaymentOutput{PaymentID: "p", OrderID: in.OrderID}, nil
	}}
	mux := setupTestServer(initiator, nil, nil)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, ev200InitiateReq("ord-1", map[string]string{"X-Identity-Id": ev200BuyerA, "X-Identity-Role": "buyer"}))
	if w.Code != http.StatusOK {
		t.Fatalf("mong 200, nhan %d: %s", w.Code, w.Body.String())
	}
	if got != ev200BuyerA {
		t.Errorf("AC-6: IdentityID phai la %s, nhan %q", ev200BuyerA, got)
	}
}

func TestEV200_AC6_Handler_Initiate_NonOwner_404_NoPaymentCreated(t *testing.T) {
	for _, status := range []string{"HELD", "PAYMENT_PENDING"} {
		status := status
		t.Run(status, func(t *testing.T) {
			mux, repo := ev200Server(t)
			ev200SeedOrder(repo, "ord-a", status, ev200BuyerA)
			if status == "PAYMENT_PENDING" {
				repo.SeedPayment(domain.Payment{
					ID: "pay-a", OrderID: "ord-a", Provider: domain.ProviderSandbox, ProviderTxnID: "sbx_a",
					AmountCents: ev200Total, Currency: "VND", Status: domain.StatusPending,
				})
			}
			w := httptest.NewRecorder()
			mux.ServeHTTP(w, ev200InitiateReq("ord-a", map[string]string{"X-Identity-Id": ev200BuyerB, "X-Identity-Role": "buyer"}))
			if w.Code != http.StatusNotFound {
				t.Fatalf("AC-6: buyer B tren don cua A mong 404, nhan %d: %s", w.Code, w.Body.String())
			}
			ord, _ := repo.GetOrder(context.Background(), "ord-a")
			if ord.Status != status {
				t.Errorf("AC-6: don phai giu %s, nhan %s", status, ord.Status)
			}
		})
	}
}

func TestEV200_AC6_Handler_Initiate_Owner_200(t *testing.T) {
	mux, repo := ev200Server(t)
	ev200SeedOrder(repo, "ord-a", "HELD", ev200BuyerA)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, ev200InitiateReq("ord-a", map[string]string{"X-Identity-Id": ev200BuyerA, "X-Identity-Role": "buyer"}))
	if w.Code != http.StatusOK {
		t.Fatalf("AC-6: chu don mong 200, nhan %d: %s", w.Code, w.Body.String())
	}
}
