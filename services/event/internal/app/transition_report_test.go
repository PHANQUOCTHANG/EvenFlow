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

func TestCloseSale_EnqueuesReportOutbox(t *testing.T) {
	repo := newFakeRepo()
	orgID := uuid.New()
	now := time.Now().UTC()
	evt, err := domain.NewEvent(orgID, "close-me", "Close Me", "Desc", "Venue", now.Add(48*time.Hour), now.Add(24*time.Hour), nil)
	if err != nil {
		t.Fatalf("NewEvent: %v", err)
	}
	evt.Status = domain.StatusOnSale
	_ = repo.Create(context.Background(), evt)

	uc := app.NewTransitionStateUseCase(repo)
	closed, err := uc.CloseSale(context.Background(), evt.ID, now, "ops-1")
	if err != nil {
		t.Fatalf("CloseSale err: %v", err)
	}
	if closed.Status != domain.StatusClosed {
		t.Fatalf("Status=%s, want CLOSED", closed.Status)
	}
	if len(repo.outbox) != 1 || repo.outbox[0].RoutingKey != app.ReportRoutingKey {
		t.Fatalf("expected 1 report outbox message, got %+v", repo.outbox)
	}
}

func TestCloseSale_RejectsDraftEvent(t *testing.T) {
	repo := newFakeRepo()
	orgID := uuid.New()
	now := time.Now().UTC()
	evt, _ := domain.NewEvent(orgID, "draft", "Draft", "Desc", "Venue", now.Add(48*time.Hour), now.Add(24*time.Hour), nil)
	_ = repo.Create(context.Background(), evt)

	uc := app.NewTransitionStateUseCase(repo)
	if _, err := uc.CloseSale(context.Background(), evt.ID, now, "ops-1"); !errors.Is(err, domain.ErrInvalidStateTransition) {
		t.Fatalf("expected ErrInvalidStateTransition, got %v", err)
	}
}
