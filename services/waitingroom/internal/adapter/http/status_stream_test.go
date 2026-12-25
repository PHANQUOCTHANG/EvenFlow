package httpadapter_test

import (
	"context"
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

type stubStatusStore struct {
	pos       domain.Position
	statusErr error
	joins     int
}

func (s *stubStatusStore) Join(_ context.Context, _, _, _ string) (httpadapter.JoinResult, error) {
	s.joins++
	return httpadapter.JoinResult{State: domain.StateLobby, Token: jti, Rank: -1, IsNew: true}, nil
}

func (s *stubStatusStore) Status(_ context.Context, _, _ string) (domain.Position, error) {
	if s.statusErr != nil {
		return domain.Position{}, s.statusErr
	}
	return s.pos, nil
}

type stubBotGuard struct {
	allow      bool
	challenge  bool
	slowLane   bool
	err        error
	called     int
	gotSignals map[string]any
}

func (b *stubBotGuard) Check(_ context.Context, _, _ string, signals map[string]any) (bool, bool, bool, error) {
	b.called++
	b.gotSignals = signals
	return b.allow, b.challenge, b.slowLane, b.err
}

type nonFlusherWriter struct {
	hdr  http.Header
	code int
	body strings.Builder
}

func (w *nonFlusherWriter) Header() http.Header         { return w.hdr }
func (w *nonFlusherWriter) WriteHeader(status int)      { w.code = status }
func (w *nonFlusherWriter) Write(p []byte) (int, error) { return w.body.Write(p) }

func TestStatus_ETag304VaLoiStore(t *testing.T) {
	store := &stubStatusStore{
		pos: domain.Position{
			State:       domain.StateQueued,
			Rank:        250,
			PollAfterMs: 5000,
		},
	}
	mux := http.NewServeMux()
	httpadapter.New(store, nil, slog.New(slog.NewTextHandler(io.Discard, nil))).
		WithQueueTokens(secret, true).Routes(mux)

	validTok := token(t, goodClaims())

	// 1. Lan dau khong co If-None-Match -> 200 kem ETag W/"QUEUED-2" (250/100 = 2)
	rec1 := do(mux, http.MethodGet, "/v1/events/e1/queue/status", verifiedBuyer(map[string]string{
		"X-Queue-Token": validTok,
	}))
	if rec1.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec1.Code, rec1.Body.String())
	}
	if got := rec1.Header().Get("ETag"); got != `W/"QUEUED-2"` {
		t.Fatalf("ETag=%q want W/\"QUEUED-2\"", got)
	}
	if got := rec1.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control=%q want no-store", got)
	}

	// 2. If-None-Match khop -> 304 Not Modified kem X-Poll-After-Ms, body rong
	rec2 := do(mux, http.MethodGet, "/v1/events/e1/queue/status", verifiedBuyer(map[string]string{
		"X-Queue-Token": validTok,
		"If-None-Match": `W/"QUEUED-2"`,
	}))
	if rec2.Code != http.StatusNotModified || rec2.Header().Get("X-Poll-After-Ms") != "5000" || rec2.Body.Len() != 0 {
		t.Fatalf("304 mismatch: code=%d poll=%q body=%q", rec2.Code, rec2.Header().Get("X-Poll-After-Ms"), rec2.Body.String())
	}

	// 3. ETag cu khong khop -> 200
	rec3 := do(mux, http.MethodGet, "/v1/events/e1/queue/status", verifiedBuyer(map[string]string{
		"X-Queue-Token": validTok,
		"If-None-Match": `W/"QUEUED-9"`,
	}))
	if rec3.Code != http.StatusOK {
		t.Fatalf("stale ETag status=%d want 200", rec3.Code)
	}

	// 4. Store loi -> 503
	store.statusErr = errors.New("redis unreachable")
	rec4 := do(mux, http.MethodGet, "/v1/events/e1/queue/status", verifiedBuyer(map[string]string{
		"X-Queue-Token": validTok,
	}))
	if rec4.Code != http.StatusServiceUnavailable {
		t.Fatalf("store err status=%d want 503", rec4.Code)
	}
}

func TestJoin_BotGuardAllowChallengeBlockFailOpen(t *testing.T) {
	cases := []struct {
		name      string
		guard     stubBotGuard
		wantCode  int
		wantJoins int
	}{
		{"cho qua va chuyen signals", stubBotGuard{allow: true}, http.StatusOK, 1},
		{"yeu cau challenge", stubBotGuard{challenge: true}, http.StatusForbidden, 0},
		{"chan bot", stubBotGuard{allow: false}, http.StatusForbidden, 0},
		{"fail-open khi antibot loi", stubBotGuard{err: errors.New("timeout")}, http.StatusOK, 1},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			store := &stubStatusStore{}
			guard := c.guard
			mux := http.NewServeMux()
			httpadapter.New(store, &guard, slog.New(slog.NewTextHandler(io.Discard, nil))).
				WithQueueTokens(secret, true).Routes(mux)

			req := httptest.NewRequest(http.MethodPost, "/v1/events/e1/queue/join", strings.NewReader(`{"signals":{"ua":"probe"}}`))
			for k, v := range verifiedBuyer(nil) {
				req.Header.Set(k, v)
			}
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, req)

			if rec.Code != c.wantCode || store.joins != c.wantJoins || guard.called != 1 {
				t.Fatalf("code=%d want=%d joins=%d wantJoins=%d called=%d", rec.Code, c.wantCode, store.joins, c.wantJoins, guard.called)
			}
			if guard.gotSignals["ua"] != "probe" {
				t.Fatalf("signals=%v", guard.gotSignals)
			}
		})
	}
}

func TestStream_NonFlusherAndContextCancelAndTerminalAdmitted(t *testing.T) {
	validTok := token(t, goodClaims())

	t.Run("non-flusher tra 500", func(t *testing.T) {
		store := &stubStatusStore{}
		mux := http.NewServeMux()
		httpadapter.New(store, nil, slog.New(slog.NewTextHandler(io.Discard, nil))).
			WithQueueTokens(secret, true).Routes(mux)

		req := httptest.NewRequest(http.MethodGet, "/v1/events/e1/queue/stream", nil)
		for k, v := range verifiedBuyer(map[string]string{"X-Queue-Token": validTok}) {
			req.Header.Set(k, v)
		}
		nf := &nonFlusherWriter{hdr: make(http.Header)}
		mux.ServeHTTP(nf, req)
		if nf.code != http.StatusInternalServerError {
			t.Fatalf("non-flusher code=%d want 500", nf.code)
		}
	})

	t.Run("context cancel dong SSE ngay lap tuc", func(t *testing.T) {
		store := &stubStatusStore{}
		mux := http.NewServeMux()
		httpadapter.New(store, nil, slog.New(slog.NewTextHandler(io.Discard, nil))).
			WithQueueTokens(secret, true).Routes(mux)

		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		req := httptest.NewRequest(http.MethodGet, "/v1/events/e1/queue/stream", nil).WithContext(ctx)
		for k, v := range verifiedBuyer(map[string]string{"X-Queue-Token": validTok}) {
			req.Header.Set(k, v)
		}
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Header().Get("Content-Type") != "text/event-stream" || rec.Header().Get("X-Accel-Buffering") != "no" {
			t.Fatalf("headers=%v", rec.Header())
		}
	})

	t.Run("terminal ADMITTED gui event position roi tu ket thuc", func(t *testing.T) {
		t.Parallel()
		store := &stubStatusStore{
			pos: domain.Position{State: domain.StateAdmitted, Rank: 0, PollAfterMs: 3000},
		}
		mux := http.NewServeMux()
		httpadapter.New(store, nil, slog.New(slog.NewTextHandler(io.Discard, nil))).
			WithQueueTokens(secret, true).Routes(mux)

		req := httptest.NewRequest(http.MethodGet, "/v1/events/e1/queue/stream", nil)
		for k, v := range verifiedBuyer(map[string]string{"X-Queue-Token": validTok}) {
			req.Header.Set(k, v)
		}
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)

		body := rec.Body.String()
		if !strings.Contains(body, "event: position\n") || !strings.Contains(body, `"ADMITTED"`) {
			t.Fatalf("unexpected SSE body=%q", body)
		}
	})
}
