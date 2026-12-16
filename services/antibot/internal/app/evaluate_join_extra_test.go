package app

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/eventflow/eventflow/services/antibot/internal/domain"
)

type metricCall struct {
	action domain.Action
	mode   domain.Mode
	rules  []string
}

type fakeMetrics struct {
	mu    sync.Mutex
	calls []metricCall
}

func (m *fakeMetrics) ObserveEvaluation(a domain.Action, mode domain.Mode, rules []string, _ time.Duration) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.calls = append(m.calls, metricCall{a, mode, rules})
}

type errFeatures struct {
	fakeFeatures
	markErr error
}

func (e *errFeatures) MarkUnblocked(context.Context, string, string, time.Duration) error {
	return e.markErr
}

type errRepo struct {
	fakeRepo
	saveErr error
	listErr error
}

func (r *errRepo) Save(ctx context.Context, d domain.Decision) error {
	_ = r.fakeRepo.Save(ctx, d)
	return r.saveErr
}

func (r *errRepo) ListByEvent(context.Context, string, int) ([]domain.Decision, error) {
	return nil, r.listErr
}

type limitRepo struct {
	fakeRepo
	gotLimit int
}

func (r *limitRepo) ListByEvent(_ context.Context, _ string, limit int) ([]domain.Decision, error) {
	r.gotLimit = limit
	return nil, nil
}

func TestEvaluateJoin_MetricsObservedWithEffectiveActionAndRules(t *testing.T) {
	mt := &fakeMetrics{}
	uc := NewEvaluateJoin(&fakeFeatures{}, nil, nil, domain.ModeEnforce, domain.DefaultThresholds(), testLogger()).WithMetrics(mt)
	res, err := uc.Execute(context.Background(), domain.EvaluationInput{
		EventID: "e", IdentityID: "i", Signals: domain.Signals{RenderToClickMs: 10},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(mt.calls) != 1 {
		t.Fatalf("expected exactly one metric observation, got %d", len(mt.calls))
	}
	c := mt.calls[0]
	if c.action != res.Action || c.mode != domain.ModeEnforce || len(c.rules) != 1 || c.rules[0] != "R2" {
		t.Fatalf("unexpected metric call %+v for result %+v", c, res)
	}
}

func TestEvaluateJoin_WithMetricsNilKeepsNoop(t *testing.T) {
	uc := NewEvaluateJoin(nil, nil, nil, domain.ModeOff, domain.DefaultThresholds(), testLogger()).WithMetrics(nil)
	if _, err := uc.Execute(context.Background(), domain.EvaluationInput{EventID: "e", IdentityID: "i"}); err != nil {
		t.Fatalf("nil metrics must fall back to noop, got err %v", err)
	}
}

func TestEvaluateJoin_ModeOffReportsMetricAndNoRules(t *testing.T) {
	mt := &fakeMetrics{}
	uc := NewEvaluateJoin(nil, nil, nil, domain.ModeOff, domain.DefaultThresholds(), testLogger()).WithMetrics(mt)
	res, err := uc.Execute(context.Background(), domain.EvaluationInput{EventID: "e", IdentityID: "i"})
	if err != nil || res.FiredRules == nil || len(res.FiredRules) != 0 {
		t.Fatalf("off mode must return empty non-nil rules, got %+v err=%v", res, err)
	}
	if len(mt.calls) != 1 || mt.calls[0].action != domain.ActionAllow || mt.calls[0].mode != domain.ModeOff {
		t.Fatalf("unexpected metrics %+v", mt.calls)
	}
}

// Shadow: BLOCK thuc te bi ha xuong SLOW_LANE nhung RawAction va decision luu van la BLOCK (BR-B1).
func TestEvaluateJoin_ShadowModeDowngradesBlockButPersistsRaw(t *testing.T) {
	repo := &fakeRepo{ch: make(chan struct{}, 1)}
	feat := &fakeFeatures{st: domain.BehaviorState{DeviceIdentityCount: 9, CardIdentityCount: 9}} // R4 0.40 + R6 0.45 + R2 0.35 = 1.0 (clamped)
	uc := NewEvaluateJoin(feat, nil, repo, domain.ModeShadow, domain.DefaultThresholds(), testLogger())
	in := domain.EvaluationInput{
		EventID: "e", IdentityID: "i", DeviceFP: "fp", IP: "1.2.3.4",
		Signals: domain.Signals{RenderToClickMs: 10},
	}
	res, err := uc.Execute(context.Background(), in)
	if err != nil {
		t.Fatal(err)
	}
	if res.RawAction != domain.ActionBlock || res.Action != domain.ActionSlowLane || !res.SlowLane || !res.Allow || res.Challenge {
		t.Fatalf("shadow should map BLOCK->SLOW_LANE (allowed), got %+v", res)
	}
	select {
	case <-repo.ch:
	case <-time.After(time.Second):
		t.Fatal("decision not saved")
	}
	saved := repo.snapshot()
	if len(saved) != 1 || saved[0].Action != domain.ActionBlock || saved[0].DeviceFP != "fp" || saved[0].IP != "1.2.3.4" ||
		saved[0].Score != res.Score || len(saved[0].FiredRules) != 3 {
		t.Fatalf("expected raw BLOCK decision with 3 rules, got %+v", saved)
	}
}

func TestEvaluateJoin_EnforceBlockDeniesEntry(t *testing.T) {
	feat := &fakeFeatures{st: domain.BehaviorState{DeviceIdentityCount: 9, CardIdentityCount: 9}}
	uc := NewEvaluateJoin(feat, nil, nil, domain.ModeEnforce, domain.DefaultThresholds(), testLogger())
	res, err := uc.Execute(context.Background(), domain.EvaluationInput{
		EventID: "e", IdentityID: "i", Signals: domain.Signals{RenderToClickMs: 10},
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Allow || res.Challenge || res.SlowLane || res.Action != domain.ActionBlock {
		t.Fatalf("expected BLOCK to deny entry, got %+v", res)
	}
}

func TestEvaluateJoin_TurnstileErrorKeepsChallenge(t *testing.T) {
	uc := NewEvaluateJoin(&fakeFeatures{}, fakeTurnstile{err: errors.New("cf down")}, nil, domain.ModeEnforce, domain.DefaultThresholds(), testLogger())
	res, err := uc.Execute(context.Background(), domain.EvaluationInput{
		EventID: "e", IdentityID: "i", TurnstileToken: "tok", Signals: domain.Signals{RenderToClickMs: 50},
	})
	if err != nil || !res.Challenge || res.Allow {
		t.Fatalf("turnstile failure must not grant a pass, got %+v err=%v", res, err)
	}
}

func TestEvaluateJoin_TurnstileRejectedKeepsChallenge(t *testing.T) {
	uc := NewEvaluateJoin(&fakeFeatures{}, fakeTurnstile{ok: false}, nil, domain.ModeEnforce, domain.DefaultThresholds(), testLogger())
	res, _ := uc.Execute(context.Background(), domain.EvaluationInput{
		EventID: "e", IdentityID: "i", TurnstileToken: "bad", Signals: domain.Signals{RenderToClickMs: 50},
	})
	if !res.Challenge || res.Allow {
		t.Fatalf("invalid token must stay CHALLENGE, got %+v", res)
	}
}

// Turnstile chi duoc goi o dai thu thach 0.30-0.60; diem thap hon thi khong ton chi phi goi.
type countingTurnstile struct{ calls int }

func (c *countingTurnstile) Verify(context.Context, string, string) (bool, error) {
	c.calls++
	return true, nil
}

func TestEvaluateJoin_TurnstileOnlyCalledInChallengeBand(t *testing.T) {
	ct := &countingTurnstile{}
	uc := NewEvaluateJoin(&fakeFeatures{}, ct, nil, domain.ModeEnforce, domain.DefaultThresholds(), testLogger())
	// diem 0 (khong luat nao) -> khong goi
	if _, err := uc.Execute(context.Background(), domain.EvaluationInput{EventID: "e", IdentityID: "i", TurnstileToken: "t"}); err != nil {
		t.Fatal(err)
	}
	if ct.calls != 0 {
		t.Fatalf("turnstile must not be called for score 0, calls=%d", ct.calls)
	}
	// diem 0.70 (R2+R5) -> lan cham, khong goi
	res, _ := uc.Execute(context.Background(), domain.EvaluationInput{
		EventID: "e", IdentityID: "i", TurnstileToken: "t",
		Signals: domain.Signals{RenderToClickMs: 10, WebDriver: true},
	})
	if ct.calls != 0 || res.Action != domain.ActionSlowLane {
		t.Fatalf("slow lane band must skip turnstile and stay SLOW_LANE, calls=%d res=%+v", ct.calls, res)
	}
}

func TestEvaluateJoin_NowMsDefaultedFromClock(t *testing.T) {
	var gotNow int64
	feat := &captureFeatures{}
	uc := NewEvaluateJoin(feat, nil, nil, domain.ModeEnforce, domain.DefaultThresholds(), testLogger())
	fixed := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	uc.now = func() time.Time { return fixed }
	if _, err := uc.Execute(context.Background(), domain.EvaluationInput{EventID: "e", IdentityID: "i"}); err != nil {
		t.Fatal(err)
	}
	gotNow = feat.in.NowMs
	if gotNow != fixed.UnixMilli() {
		t.Fatalf("NowMs=%d want %d", gotNow, fixed.UnixMilli())
	}
	if _, err := uc.Execute(context.Background(), domain.EvaluationInput{EventID: "e", IdentityID: "i", NowMs: 42}); err != nil {
		t.Fatal(err)
	}
	if feat.in.NowMs != 42 {
		t.Fatalf("explicit NowMs must be kept, got %d", feat.in.NowMs)
	}
}

type captureFeatures struct{ in domain.EvaluationInput }

func (c *captureFeatures) RecordAndFetch(_ context.Context, in domain.EvaluationInput) (domain.BehaviorState, error) {
	c.in = in
	return domain.BehaviorState{}, nil
}
func (c *captureFeatures) MarkUnblocked(context.Context, string, string, time.Duration) error {
	return nil
}

func TestEvaluateJoin_AllowWithoutRulesIsNotPersisted(t *testing.T) {
	repo := &fakeRepo{ch: make(chan struct{}, 1)}
	uc := NewEvaluateJoin(&fakeFeatures{}, nil, repo, domain.ModeEnforce, domain.DefaultThresholds(), testLogger())
	res, err := uc.Execute(context.Background(), domain.EvaluationInput{EventID: "e", IdentityID: "i"})
	if err != nil || !res.Allow || res.Score != 0 {
		t.Fatalf("expected clean allow, got %+v err=%v", res, err)
	}
	select {
	case <-repo.ch:
		t.Fatal("clean ALLOW with no fired rule must not write bot_decisions")
	case <-time.After(100 * time.Millisecond):
	}
}

func TestEvaluateJoin_SaveFailureDoesNotFailRequest(t *testing.T) {
	repo := &errRepo{saveErr: errors.New("pg down")}
	repo.ch = make(chan struct{}, 1)
	uc := NewEvaluateJoin(&fakeFeatures{}, nil, repo, domain.ModeEnforce, domain.DefaultThresholds(), testLogger())
	res, err := uc.Execute(context.Background(), domain.EvaluationInput{
		EventID: "e", IdentityID: "i", Signals: domain.Signals{RenderToClickMs: 10},
	})
	if err != nil || res.Action != domain.ActionChallenge {
		t.Fatalf("persist failure must not affect verdict, got %+v err=%v", res, err)
	}
	select {
	case <-repo.ch:
	case <-time.After(time.Second):
		t.Fatal("save was not attempted")
	}
}

func TestManageDecisions_ListByEventClampsLimit(t *testing.T) {
	for _, tc := range []struct{ in, want int }{{-5, 50}, {0, 50}, {10, 10}, {200, 200}, {201, 50}} {
		repo := &limitRepo{}
		m := NewManageDecisions(repo, nil)
		if _, err := m.ListByEvent(context.Background(), "e", tc.in); err != nil {
			t.Fatal(err)
		}
		if repo.gotLimit != tc.want {
			t.Errorf("limit %d -> %d want %d", tc.in, repo.gotLimit, tc.want)
		}
	}
}

func TestManageDecisions_ListByEventPropagatesError(t *testing.T) {
	want := errors.New("boom")
	m := NewManageDecisions(&errRepo{listErr: want}, nil)
	if _, err := m.ListByEvent(context.Background(), "e", 10); !errors.Is(err, want) {
		t.Fatalf("expected repo error, got %v", err)
	}
}

func TestManageDecisions_UnblockValidationAndErrors(t *testing.T) {
	m := NewManageDecisions(&fakeRepo{}, &fakeFeatures{})
	if err := m.Unblock(context.Background(), "", "i"); !errors.Is(err, ErrMissingEventOrIdentity) {
		t.Fatalf("missing event: got %v", err)
	}
	if err := m.Unblock(context.Background(), "e", ""); !errors.Is(err, ErrMissingEventOrIdentity) {
		t.Fatalf("missing identity: got %v", err)
	}

	// Loi feature store: tra loi va KHONG ghi audit.
	markErr := errors.New("redis down")
	repo := &fakeRepo{}
	m2 := NewManageDecisions(repo, &errFeatures{markErr: markErr})
	if err := m2.Unblock(context.Background(), "e", "i"); !errors.Is(err, markErr) {
		t.Fatalf("expected feature error, got %v", err)
	}
	if len(repo.snapshot()) != 0 {
		t.Fatal("audit record must not be written when un-block failed")
	}

	// Loi repo duoc tra ve.
	saveErr := errors.New("pg down")
	m3 := NewManageDecisions(&errRepo{saveErr: saveErr}, &fakeFeatures{})
	if err := m3.Unblock(context.Background(), "e", "i"); !errors.Is(err, saveErr) {
		t.Fatalf("expected repo error, got %v", err)
	}
}

func TestManageDecisions_UnblockWithNilDependencies(t *testing.T) {
	if err := NewManageDecisions(nil, nil).Unblock(context.Background(), "e", "i"); err != nil {
		t.Fatalf("nil deps must be tolerated, got %v", err)
	}
}

func TestManageDecisions_UnblockRecordsAllowAudit(t *testing.T) {
	repo := &fakeRepo{}
	if err := NewManageDecisions(repo, &fakeFeatures{}).Unblock(context.Background(), "e1", "i1"); err != nil {
		t.Fatal(err)
	}
	s := repo.snapshot()
	if len(s) != 1 || s[0].EventID != "e1" || s[0].IdentityID != "i1" || s[0].Action != domain.ActionAllow || s[0].Score != 0 || s[0].CreatedAt.IsZero() {
		t.Fatalf("unexpected audit %+v", s)
	}
}
