package httpadapter_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	httpadapter "github.com/eventflow/eventflow/services/waitingroom/internal/adapter/http"
	"github.com/eventflow/eventflow/services/waitingroom/internal/domain"
)

type slowLaneStore struct {
	joinCalls         int
	slowLaneCalls     int
	gotSlowLaneValues []bool
}

func (s *slowLaneStore) Join(_ context.Context, _, _, _ string) (httpadapter.JoinResult, error) {
	s.joinCalls++
	return httpadapter.JoinResult{State: domain.StateQueued, Token: jti, Rank: 1, IsNew: true}, nil
}

func (s *slowLaneStore) JoinWithLane(_ context.Context, _, _, _ string, slowLane bool) (httpadapter.JoinResult, error) {
	s.slowLaneCalls++
	s.gotSlowLaneValues = append(s.gotSlowLaneValues, slowLane)
	return httpadapter.JoinResult{State: domain.StateQueued, Token: jti, Rank: 1, IsNew: true}, nil
}

func (s *slowLaneStore) Status(_ context.Context, _, _ string) (domain.Position, error) {
	return domain.Position{State: domain.StateQueued}, nil
}

func postJoin(mux http.Handler, body string, extraHdr map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/v1/events/e1/queue/join", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	for k, v := range verifiedBuyer(extraHdr) {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func TestJoin_AntibotRFC7807ProblemTypes(t *testing.T) {
	t.Run("challenge tra 403 /problems/bot-challenge va khong join", func(t *testing.T) {
		store := &slowLaneStore{}
		guard := &stubBotGuard{allow: false, challenge: true}
		mux := http.NewServeMux()
		httpadapter.New(store, guard, slog.New(slog.NewTextHandler(io.Discard, nil))).
			WithQueueTokens(secret, true).Routes(mux)

		rec := postJoin(mux, `{"signals":{"mouse_moves":0}}`, nil)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("status=%d want=403 body=%s", rec.Code, rec.Body.String())
		}
		if got := problemType(rec); got != httpadapter.ProblemBotChallenge {
			t.Fatalf("type=%q want=%q", got, httpadapter.ProblemBotChallenge)
		}
		if store.joinCalls != 0 || store.slowLaneCalls != 0 {
			t.Fatalf("store phai khong duoc goi: join=%d slow=%d", store.joinCalls, store.slowLaneCalls)
		}
	})

	t.Run("block tra 403 /problems/bot-blocked va khong join", func(t *testing.T) {
		store := &slowLaneStore{}
		guard := &stubBotGuard{allow: false, challenge: false}
		mux := http.NewServeMux()
		httpadapter.New(store, guard, slog.New(slog.NewTextHandler(io.Discard, nil))).
			WithQueueTokens(secret, true).Routes(mux)

		rec := postJoin(mux, `{"signals":{"webdriver":true}}`, nil)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("status=%d want=403 body=%s", rec.Code, rec.Body.String())
		}
		if got := problemType(rec); got != httpadapter.ProblemBotBlocked {
			t.Fatalf("type=%q want=%q", got, httpadapter.ProblemBotBlocked)
		}
		if store.joinCalls != 0 || store.slowLaneCalls != 0 {
			t.Fatalf("store phai khong duoc goi: join=%d slow=%d", store.joinCalls, store.slowLaneCalls)
		}
	})
}

func TestJoin_TurnstileTokenForwardingAndPrecedence(t *testing.T) {
	t.Run("turnstile_token trong body duoc chuyen tiep va uu tien hon header", func(t *testing.T) {
		store := &slowLaneStore{}
		guard := &stubBotGuard{allow: true}
		mux := http.NewServeMux()
		httpadapter.New(store, guard, slog.New(slog.NewTextHandler(io.Discard, nil))).
			WithQueueTokens(secret, true).Routes(mux)

		rec := postJoin(mux, `{"turnstile_token":"body-tok","signals":{}}`, map[string]string{
			"X-Turnstile-Token": "hdr-tok",
		})
		if rec.Code != http.StatusOK {
			t.Fatalf("status=%d want=200 body=%s", rec.Code, rec.Body.String())
		}
		if got := guard.gotSignals["_turnstile_token"]; got != "body-tok" {
			t.Fatalf("_turnstile_token=%v want=body-tok", got)
		}
		var body map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("decode body: %v", err)
		}
		if tok, _ := body["queue_token"].(string); tok == "" {
			t.Fatalf("mong nhan queue_token ky hop le, nhan %v", body)
		}
	})

	t.Run("dung X-Turnstile-Token khi body khong co token", func(t *testing.T) {
		store := &slowLaneStore{}
		guard := &stubBotGuard{allow: true}
		mux := http.NewServeMux()
		httpadapter.New(store, guard, slog.New(slog.NewTextHandler(io.Discard, nil))).
			WithQueueTokens(secret, true).Routes(mux)

		rec := postJoin(mux, `{"signals":{}}`, map[string]string{
			"X-Turnstile-Token": "hdr-tok",
		})
		if rec.Code != http.StatusOK {
			t.Fatalf("status=%d want=200 body=%s", rec.Code, rec.Body.String())
		}
		if got := guard.gotSignals["_turnstile_token"]; got != "hdr-tok" {
			t.Fatalf("_turnstile_token=%v want=hdr-tok", got)
		}
	})
}

func TestJoin_SlowLaneRoutingAndShadowResponse(t *testing.T) {
	t.Run("slow_lane=true goi JoinWithLane(true) va khong lo slow_lane trong response", func(t *testing.T) {
		store := &slowLaneStore{}
		guard := &stubBotGuard{allow: true, slowLane: true}
		mux := http.NewServeMux()
		httpadapter.New(store, guard, slog.New(slog.NewTextHandler(io.Discard, nil))).
			WithQueueTokens(secret, true).Routes(mux)

		rec := postJoin(mux, `{"signals":{}}`, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("status=%d want=200 body=%s", rec.Code, rec.Body.String())
		}
		if store.slowLaneCalls != 1 || len(store.gotSlowLaneValues) != 1 || !store.gotSlowLaneValues[0] {
			t.Fatalf("mong goi JoinWithLane(true), got slowCalls=%d vals=%v joinCalls=%d",
				store.slowLaneCalls, store.gotSlowLaneValues, store.joinCalls)
		}
		var body map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("decode body: %v", err)
		}
		if _, leaked := body["slow_lane"]; leaked {
			t.Fatalf("khong duoc lo slow_lane ra client response (shadow mode): %v", body)
		}
	})

	t.Run("store khong implement SlowLaneQueueStore van fallback sang Join", func(t *testing.T) {
		store := &stubStatusStore{}
		guard := &stubBotGuard{allow: true, slowLane: true}
		mux := http.NewServeMux()
		httpadapter.New(store, guard, slog.New(slog.NewTextHandler(io.Discard, nil))).
			WithQueueTokens(secret, true).Routes(mux)

		rec := postJoin(mux, `{"signals":{}}`, nil)
		if rec.Code != http.StatusOK || store.joins != 1 {
			t.Fatalf("status=%d joins=%d want=200/1", rec.Code, store.joins)
		}
	})

	t.Run("allow=true slow_lane=false goi Join binh thuong", func(t *testing.T) {
		store := &slowLaneStore{}
		guard := &stubBotGuard{allow: true, slowLane: false}
		mux := http.NewServeMux()
		httpadapter.New(store, guard, slog.New(slog.NewTextHandler(io.Discard, nil))).
			WithQueueTokens(secret, true).Routes(mux)

		rec := postJoin(mux, `{"signals":{}}`, nil)
		if rec.Code != http.StatusOK || store.joinCalls != 1 || store.slowLaneCalls != 0 {
			t.Fatalf("status=%d joinCalls=%d slowCalls=%d want=200/1/0", rec.Code, store.joinCalls, store.slowLaneCalls)
		}
	})

	t.Run("antibot loi thi fail-open goi Join binh thuong", func(t *testing.T) {
		store := &slowLaneStore{}
		guard := &stubBotGuard{allow: false, slowLane: true, err: errors.New("antibot timeout")}
		mux := http.NewServeMux()
		httpadapter.New(store, guard, slog.New(slog.NewTextHandler(io.Discard, nil))).
			WithQueueTokens(secret, true).Routes(mux)

		rec := postJoin(mux, `{"signals":{}}`, nil)
		if rec.Code != http.StatusOK || store.joinCalls != 1 || store.slowLaneCalls != 0 {
			t.Fatalf("status=%d joinCalls=%d slowCalls=%d want=200/1/0", rec.Code, store.joinCalls, store.slowLaneCalls)
		}
	})
}
