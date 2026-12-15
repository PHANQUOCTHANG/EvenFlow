// Package app chua cac use case dieu phoi nghiep vu anti-bot.
package app

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/eventflow/eventflow/services/antibot/internal/domain"
	"github.com/eventflow/eventflow/services/antibot/internal/port"
)

var (
	ErrMissingEventOrIdentity = errors.New("thieu event_id hoac identity_id")
)

type EvaluationResult struct {
	Allow      bool          `json:"allow"`
	Challenge  bool          `json:"challenge"`
	SlowLane   bool          `json:"slow_lane"`
	Action     domain.Action `json:"action"`
	RawAction  domain.Action `json:"raw_action"`
	Score      float64       `json:"score"`
	FiredRules []string      `json:"fired_rules"`
}

type EvaluateJoin struct {
	features  port.FeatureStore
	turnstile port.TurnstileVerifier
	repo      port.DecisionRepository
	metrics   port.Metrics
	mode      domain.Mode
	th        domain.Thresholds
	log       *slog.Logger
	now       func() time.Time
}

func NewEvaluateJoin(
	features port.FeatureStore,
	turnstile port.TurnstileVerifier,
	repo port.DecisionRepository,
	mode domain.Mode,
	th domain.Thresholds,
	log *slog.Logger,
) *EvaluateJoin {
	return &EvaluateJoin{
		features:  features,
		turnstile: turnstile,
		repo:      repo,
		metrics:   noopMetrics{},
		mode:      mode,
		th:        th,
		log:       log,
		now:       time.Now,
	}
}

func (uc *EvaluateJoin) WithMetrics(m port.Metrics) *EvaluateJoin {
	if m != nil {
		uc.metrics = m
	}
	return uc
}

func (uc *EvaluateJoin) Execute(ctx context.Context, in domain.EvaluationInput) (EvaluationResult, error) {
	start := time.Now()
	if in.EventID == "" || in.IdentityID == "" {
		return EvaluationResult{}, ErrMissingEventOrIdentity
	}
	if uc.mode == domain.ModeOff {
		res := EvaluationResult{
			Allow:      true,
			Action:     domain.ActionAllow,
			RawAction:  domain.ActionAllow,
			FiredRules: []string{},
		}
		uc.metrics.ObserveEvaluation(res.Action, uc.mode, nil, time.Since(start))
		return res, nil
	}

	if in.NowMs == 0 {
		in.NowMs = uc.now().UnixMilli()
	}

	var state domain.BehaviorState
	if uc.features != nil {
		st, err := uc.features.RecordAndFetch(ctx, in)
		if err != nil {
			uc.log.Warn("khong doc duoc feature store, tiep tuc voi tin hieu request", "err", err)
		} else {
			state = st
		}
	}

	score, hits := domain.EvaluateRules(in, state, uc.th)

	turnstileOK := false
	if score >= uc.th.ChallengeScoreMin && score < uc.th.SlowLaneScoreMin &&
		in.TurnstileToken != "" && uc.turnstile != nil {
		ok, err := uc.turnstile.Verify(ctx, in.TurnstileToken, in.IP)
		if err != nil {
			uc.log.Warn("xac minh turnstile loi", "err", err)
		} else {
			turnstileOK = ok
		}
	}

	rawAction, effectiveAction := domain.Classify(score, turnstileOK, uc.th, uc.mode)
	ruleNames := make([]string, 0, len(hits))
	for _, h := range hits {
		ruleNames = append(ruleNames, string(h.ID))
	}

	if uc.repo != nil && (rawAction != domain.ActionAllow || len(ruleNames) > 0) {
		dec := domain.Decision{
			EventID:    in.EventID,
			IdentityID: in.IdentityID,
			DeviceFP:   in.DeviceFP,
			IP:         in.IP,
			Score:      score,
			Action:     rawAction,
			FiredRules: ruleNames,
			CreatedAt:  uc.now().UTC(),
		}
		// Ghi Postgres bat dong bo de khong tang p99 duong nong in-path.
		go func(d domain.Decision) {
			wctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			if err := uc.repo.Save(wctx, d); err != nil {
				uc.log.Warn("luu bot_decisions that bai", "event", d.EventID, "err", err)
			}
		}(dec)
	}

	out := EvaluationResult{
		Allow:      effectiveAction == domain.ActionAllow || effectiveAction == domain.ActionSlowLane,
		Challenge:  effectiveAction == domain.ActionChallenge,
		SlowLane:   effectiveAction == domain.ActionSlowLane,
		Action:     effectiveAction,
		RawAction:  rawAction,
		Score:      score,
		FiredRules: ruleNames,
	}
	uc.metrics.ObserveEvaluation(effectiveAction, uc.mode, ruleNames, time.Since(start))
	return out, nil
}

// ManageDecisions phuc vu Moderator/Ops tra cuu quyet dinh va go chan (BR-B1).
type ManageDecisions struct {
	repo     port.DecisionRepository
	features port.FeatureStore
}

func NewManageDecisions(repo port.DecisionRepository, features port.FeatureStore) *ManageDecisions {
	return &ManageDecisions{repo: repo, features: features}
}

func (m *ManageDecisions) ListByEvent(ctx context.Context, eventID string, limit int) ([]domain.Decision, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	return m.repo.ListByEvent(ctx, eventID, limit)
}

func (m *ManageDecisions) Unblock(ctx context.Context, eventID, identityID string) error {
	if eventID == "" || identityID == "" {
		return ErrMissingEventOrIdentity
	}
	if m.features != nil {
		if err := m.features.MarkUnblocked(ctx, eventID, identityID, 24*time.Hour); err != nil {
			return err
		}
	}
	if m.repo != nil {
		return m.repo.Save(ctx, domain.Decision{
			EventID:    eventID,
			IdentityID: identityID,
			Score:      0,
			Action:     domain.ActionAllow,
			FiredRules: []string{"MANUAL_UNBLOCK"},
			CreatedAt:  time.Now().UTC(),
		})
	}
	return nil
}

type noopMetrics struct{}

func (noopMetrics) ObserveEvaluation(domain.Action, domain.Mode, []string, time.Duration) {}
