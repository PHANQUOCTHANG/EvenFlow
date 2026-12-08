package app_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/eventflow/eventflow/services/event/internal/app"
	"github.com/eventflow/eventflow/services/event/internal/domain"
	"github.com/google/uuid"
)

type fakePrewarmRepo struct {
	candidates []domain.PrewarmEventCandidate
	err        error
	gotSince   time.Time
}

func (f *fakePrewarmRepo) ListPrewarmCandidates(_ context.Context, earliest time.Time) ([]domain.PrewarmEventCandidate, error) {
	f.gotSince = earliest
	if f.err != nil {
		return nil, f.err
	}
	return f.candidates, nil
}

func TestGetPrewarmScheduleUseCase(t *testing.T) {
	now := time.Date(2026, 12, 8, 14, 0, 0, 0, time.UTC)

	t.Run("mac dinh lead 30m hold 15m va truyen earliest dung cho repo", func(t *testing.T) {
		repo := &fakePrewarmRepo{
			candidates: []domain.PrewarmEventCandidate{
				{
					ID:          uuid.New(),
					Title:       "Live Concert",
					Status:      domain.StatusScheduled,
					SaleStartAt: now.Add(20 * time.Minute),
					TotalQuota:  2000,
				},
			},
		}
		uc := app.NewGetPrewarmScheduleUseCase(repo)

		plan, err := uc.Execute(context.Background(), app.GetPrewarmScheduleInput{
			Now:  now,
			Hold: -1,
		})
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		wantSince := now.Add(-domain.DefaultPrewarmHold)
		if !repo.gotSince.Equal(wantSince) {
			t.Fatalf("earliestSaleStart=%s, want %s", repo.gotSince, wantSince)
		}
		if !plan.PrewarmActive {
			t.Fatal("expected PrewarmActive=true")
		}
		if len(plan.ActiveEvents) != 1 {
			t.Fatalf("expected 1 active event, got %d", len(plan.ActiveEvents))
		}
	})

	t.Run("loi repo tra ve loi ro rang", func(t *testing.T) {
		repo := &fakePrewarmRepo{err: errors.New("db down")}
		uc := app.NewGetPrewarmScheduleUseCase(repo)
		if _, err := uc.Execute(context.Background(), app.GetPrewarmScheduleInput{Now: now}); err == nil {
			t.Fatal("expected error from repository")
		}
	})

	t.Run("repo nil van tra plan rong an toan", func(t *testing.T) {
		uc := app.NewGetPrewarmScheduleUseCase(nil)
		plan, err := uc.Execute(context.Background(), app.GetPrewarmScheduleInput{Now: now})
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if plan.PrewarmActive {
			t.Fatal("expected PrewarmActive=false with nil repo")
		}
	})
}
