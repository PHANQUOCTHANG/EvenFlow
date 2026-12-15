package app

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/eventflow/eventflow/services/antibot/internal/domain"
)

type fakeFeatures struct {
	st        domain.BehaviorState
	err       error
	unblocked bool
}

func (f *fakeFeatures) RecordAndFetch(context.Context, domain.EvaluationInput) (domain.BehaviorState, error) {
	return f.st, f.err
}

func (f *fakeFeatures) MarkUnblocked(context.Context, string, string, time.Duration) error {
	f.unblocked = true
	return nil
}

type fakeTurnstile struct {
	ok  bool
	err error
}

func (f fakeTurnstile) Verify(context.Context, string, string) (bool, error) {
	return f.ok, f.err
}

type fakeRepo struct {
	mu    sync.Mutex
	saved []domain.Decision
	list  []domain.Decision
	ch    chan struct{}
}

func (r *fakeRepo) Save(_ context.Context, d domain.Decision) error {
	r.mu.Lock()
	r.saved = append(r.saved, d)
	r.mu.Unlock()
	if r.ch != nil {
		select {
		case r.ch <- struct{}{}:
		default:
		}
	}
	return nil
}

func (r *fakeRepo) snapshot() []domain.Decision {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]domain.Decision, len(r.saved))
	copy(out, r.saved)
	return out
}

func (r *fakeRepo) ListByEvent(context.Context, string, int) ([]domain.Decision, error) {
	return r.list, nil
}

func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func TestEvaluateJoin_ChallengeAndTurnstileBypass(t *testing.T) {
	repo := &fakeRepo{ch: make(chan struct{}, 2)}
	in := domain.EvaluationInput{
		EventID:    "ev-1",
		IdentityID: "id-1",
		IP:         "10.0.0.1",
		Signals:    domain.Signals{RenderToClickMs: 50},
	}

	ucNoTok := NewEvaluateJoin(&fakeFeatures{}, fakeTurnstile{ok: true}, repo, domain.ModeEnforce, domain.DefaultThresholds(), testLogger())
	res, err := ucNoTok.Execute(context.Background(), in)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if !res.Challenge || res.Allow || res.Action != domain.ActionChallenge {
		t.Fatalf("expected CHALLENGE, got %+v", res)
	}
	select {
	case <-repo.ch:
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for async bot_decisions save")
	}
	saved := repo.snapshot()
	if len(saved) != 1 || saved[0].Action != domain.ActionChallenge {
		t.Fatalf("expected decision saved, got %+v", saved)
	}

	in.TurnstileToken = "valid-tok"
	res2, err := ucNoTok.Execute(context.Background(), in)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if !res2.Allow || res2.Challenge || res2.Action != domain.ActionAllow {
		t.Fatalf("expected ALLOW after turnstile, got %+v", res2)
	}
}

func TestEvaluateJoin_MissingIDsAndModeOffAndFeatureError(t *testing.T) {
	uc := NewEvaluateJoin(&fakeFeatures{err: errors.New("redis down")}, nil, nil, domain.ModeEnforce, domain.DefaultThresholds(), testLogger())
	if _, err := uc.Execute(context.Background(), domain.EvaluationInput{}); !errors.Is(err, ErrMissingEventOrIdentity) {
		t.Fatalf("expected ErrMissingEventOrIdentity, got %v", err)
	}
	res, err := uc.Execute(context.Background(), domain.EvaluationInput{EventID: "e", IdentityID: "i"})
	if err != nil || !res.Allow {
		t.Fatalf("expected fail-safe allow when feature store fails, got %+v err=%v", res, err)
	}

	ucOff := NewEvaluateJoin(nil, nil, nil, domain.ModeOff, domain.DefaultThresholds(), testLogger())
	resOff, err := ucOff.Execute(context.Background(), domain.EvaluationInput{EventID: "e", IdentityID: "i"})
	if err != nil || !resOff.Allow || resOff.Action != domain.ActionAllow {
		t.Fatalf("expected ALLOW in off mode, got %+v err=%v", resOff, err)
	}
}

func TestManageDecisions_ListAndUnblock(t *testing.T) {
	feat := &fakeFeatures{}
	repo := &fakeRepo{list: []domain.Decision{{EventID: "e", IdentityID: "i", Action: domain.ActionBlock}}}
	m := NewManageDecisions(repo, feat)

	list, err := m.ListByEvent(context.Background(), "e", 0)
	if err != nil || len(list) != 1 {
		t.Fatalf("expected 1 decision, got %d err=%v", len(list), err)
	}
	if err := m.Unblock(context.Background(), "e", "i"); err != nil {
		t.Fatalf("unblock err: %v", err)
	}
	saved := repo.snapshot()
	if !feat.unblocked || len(saved) != 1 || saved[0].FiredRules[0] != "MANUAL_UNBLOCK" {
		t.Fatalf("expected unblock persisted, feat=%+v saved=%+v", feat, saved)
	}
}
