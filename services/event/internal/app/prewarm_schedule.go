package app

import (
	"context"
	"time"

	"github.com/eventflow/eventflow/services/event/internal/domain"
	"github.com/eventflow/eventflow/services/event/internal/port"
)

// GetPrewarmScheduleInput tham so tinh cua so pre-warm.
type GetPrewarmScheduleInput struct {
	Now  time.Time
	Lead time.Duration
	Hold time.Duration
}

// GetPrewarmScheduleUseCase tong hop lich pre-warm tu cac su kien sap mo ban (EV-192).
type GetPrewarmScheduleUseCase interface {
	Execute(ctx context.Context, input GetPrewarmScheduleInput) (domain.PrewarmPlan, error)
}

type getPrewarmScheduleUseCase struct {
	repo port.PrewarmScheduleRepository
}

// NewGetPrewarmScheduleUseCase tao use case doc lich pre-warm.
func NewGetPrewarmScheduleUseCase(repo port.PrewarmScheduleRepository) GetPrewarmScheduleUseCase {
	return &getPrewarmScheduleUseCase{repo: repo}
}

func (uc *getPrewarmScheduleUseCase) Execute(
	ctx context.Context,
	input GetPrewarmScheduleInput,
) (domain.PrewarmPlan, error) {
	now := input.Now
	if now.IsZero() {
		now = time.Now().UTC()
	} else {
		now = now.UTC()
	}

	lead := input.Lead
	if lead <= 0 {
		lead = domain.DefaultPrewarmLead
	}
	hold := input.Hold
	if hold < 0 {
		hold = domain.DefaultPrewarmHold
	}

	if uc == nil || uc.repo == nil {
		return domain.BuildPrewarmPlan(now, lead, hold, nil, nil), nil
	}

	earliest := now.Add(-hold)
	candidates, err := uc.repo.ListPrewarmCandidates(ctx, earliest)
	if err != nil {
		return domain.PrewarmPlan{}, err
	}

	return domain.BuildPrewarmPlan(now, lead, hold, candidates, nil), nil
}
