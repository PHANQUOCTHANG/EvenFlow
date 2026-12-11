package http_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	adapterHTTP "github.com/eventflow/eventflow/services/event/internal/adapter/http"
	"github.com/eventflow/eventflow/services/event/internal/app"
	"github.com/eventflow/eventflow/services/event/internal/domain"
	"github.com/google/uuid"
)

type stubPrewarmUC struct {
	gotInput app.GetPrewarmScheduleInput
	plan     domain.PrewarmPlan
	err      error
}

func (s *stubPrewarmUC) Execute(_ context.Context, input app.GetPrewarmScheduleInput) (domain.PrewarmPlan, error) {
	s.gotInput = input
	if s.err != nil {
		return domain.PrewarmPlan{}, s.err
	}
	return s.plan, nil
}

func TestGetPrewarmScheduleHTTP(t *testing.T) {
	repo := newTestRepo()
	h := adapterHTTP.NewEventHandler(
		app.NewCreateEventUseCase(repo),
		app.NewUpdateEventUseCase(repo),
		app.NewManageTiersUseCase(repo),
		app.NewTransitionStateUseCase(repo),
		app.NewGetEventUseCase(repo),
	)

	stub := &stubPrewarmUC{
		plan: domain.BuildPrewarmPlan(
			time.Now().UTC(),
			30*time.Minute,
			15*time.Minute,
			[]domain.PrewarmEventCandidate{
				{
					ID:          uuid.New(),
					Title:       "Mega Show",
					Status:      domain.StatusScheduled,
					SaleStartAt: time.Now().UTC().Add(20 * time.Minute),
					TotalQuota:  1000,
				},
			},
			nil,
		),
	}
	h.WithPrewarm(stub)
	router := adapterHTTP.NewRouter(h)

	t.Run("trả schedule hop le va truyen lead/hold dung", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/internal/v1/events/prewarm-schedule?lead_seconds=1800&hold_seconds=600", nil)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status=%d, want 200; body=%s", rec.Code, rec.Body.String())
		}
		if stub.gotInput.Lead != 30*time.Minute || stub.gotInput.Hold != 10*time.Minute {
			t.Fatalf("unexpected parsed lead/hold: %+v", stub.gotInput)
		}
		var body domain.PrewarmPlan
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("unmarshal response: %v", err)
		}
		if !body.PrewarmActive || len(body.ActiveEvents) != 1 {
			t.Fatalf("unexpected plan payload: %+v", body)
		}
	})

	t.Run("tham so khong hop le tra 400", func(t *testing.T) {
		for _, url := range []string{
			"/internal/v1/events/prewarm-schedule?lead_seconds=0",
			"/internal/v1/events/prewarm-schedule?lead_seconds=abc",
			"/internal/v1/events/prewarm-schedule?hold_seconds=-5",
		} {
			req := httptest.NewRequest(http.MethodGet, url, nil)
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("url=%s status=%d, want 400", url, rec.Code)
			}
		}
	})
}
