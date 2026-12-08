package httpadapter_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"testing"
	"time"

	httpadapter "github.com/eventflow/eventflow/services/waitingroom/internal/adapter/http"
	"github.com/eventflow/eventflow/services/waitingroom/internal/domain"
)

type fakeHB struct {
	fakeStore
	res HeartbeatStub
	err error
}

type HeartbeatStub struct {
	State domain.State
	Rank  int64
}

func (f *fakeHB) Heartbeat(_ context.Context, _, _ string) (httpadapter.HeartbeatResult, error) {
	if f.err != nil {
		return httpadapter.HeartbeatResult{}, f.err
	}
	return httpadapter.HeartbeatResult{
		State:           f.res.State,
		Rank:            f.res.Rank,
		GraceDeadlineMs: domain.GraceDeadlineMs(time.Now()),
		HeartbeatMs:     domain.HeartbeatInterval.Milliseconds(),
	}, nil
}

func TestHeartbeatEndpoint(t *testing.T) {
	validTok := token(t, goodClaims())

	t.Run("200 va tra grace_deadline_ms khi token hop le", func(t *testing.T) {
		hb := &fakeHB{res: HeartbeatStub{State: domain.StateQueued, Rank: 42}}
		mux := http.NewServeMux()
		httpadapter.New(hb, nil, slog.New(slog.NewTextHandler(io.Discard, nil))).
			WithQueueTokens(secret, true).
			WithHeartbeater(hb).
			Routes(mux)

		rec := do(mux, http.MethodPost, "/v1/events/e1/queue/heartbeat",
			verifiedBuyer(map[string]string{"X-Queue-Token": validTok}))
		if rec.Code != http.StatusOK {
			t.Fatalf("got %d (%s), want 200", rec.Code, rec.Body.String())
		}
		var body httpadapter.HeartbeatResult
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if body.State != domain.StateQueued || body.Rank != 42 || body.GraceDeadlineMs == 0 || body.HeartbeatMs <= 0 {
			t.Fatalf("unexpected response: %+v", body)
		}
	})

	t.Run("403 khi dung token cua nguoi khac", func(t *testing.T) {
		hb := &fakeHB{res: HeartbeatStub{State: domain.StateQueued, Rank: 1}}
		mux := http.NewServeMux()
		httpadapter.New(hb, nil, slog.New(slog.NewTextHandler(io.Discard, nil))).
			WithQueueTokens(secret, true).
			WithHeartbeater(hb).
			Routes(mux)

		hdr := verifiedBuyer(map[string]string{"X-Identity-Id": otherID, "X-Queue-Token": validTok})
		rec := do(mux, http.MethodPost, "/v1/events/e1/queue/heartbeat", hdr)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("got %d, want 403", rec.Code)
		}
	})

	t.Run("503 khi store loi", func(t *testing.T) {
		hb := &fakeHB{err: errors.New("redis timeout")}
		mux := http.NewServeMux()
		httpadapter.New(hb, nil, slog.New(slog.NewTextHandler(io.Discard, nil))).
			WithQueueTokens(secret, true).
			WithHeartbeater(hb).
			Routes(mux)

		rec := do(mux, http.MethodPost, "/v1/events/e1/queue/heartbeat",
			verifiedBuyer(map[string]string{"X-Queue-Token": validTok}))
		if rec.Code != http.StatusServiceUnavailable {
			t.Fatalf("got %d, want 503", rec.Code)
		}
	})
}
