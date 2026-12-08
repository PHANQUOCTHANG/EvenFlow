package app_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/eventflow/eventflow/services/event/internal/app"
	"github.com/eventflow/eventflow/services/event/internal/domain"
	"github.com/google/uuid"
)

type fakeReportRepo struct {
	metrics *domain.PostSaleMetrics
	reports map[uuid.UUID]*domain.SaleReport
	err     error
}

func newFakeReportRepo() *fakeReportRepo {
	return &fakeReportRepo{
		reports: make(map[uuid.UUID]*domain.SaleReport),
	}
}

func (r *fakeReportRepo) ComputePostSaleMetrics(_ context.Context, eventID uuid.UUID) (*domain.PostSaleMetrics, error) {
	if r.err != nil {
		return nil, r.err
	}
	if r.metrics != nil {
		return r.metrics, nil
	}
	return &domain.PostSaleMetrics{EventID: eventID, Title: "Show"}, nil
}

func (r *fakeReportRepo) SaveReport(_ context.Context, report *domain.SaleReport) error {
	if r.err != nil {
		return r.err
	}
	r.reports[report.EventID] = report
	return nil
}

func (r *fakeReportRepo) GetLatestReportByEventID(_ context.Context, eventID uuid.UUID) (*domain.SaleReport, error) {
	if r.err != nil {
		return nil, r.err
	}
	rep, ok := r.reports[eventID]
	if !ok {
		return nil, domain.ErrSaleReportNotFound
	}
	return rep, nil
}

func TestSaleReportUseCase(t *testing.T) {
	ctx := context.Background()
	owner := uuid.New()
	other := uuid.New()
	now := time.Now().UTC()

	eventRepo := newFakeRepo()
	evt, _ := domain.NewEvent(owner, "concert", "Concert", "Desc", "My Dinh", now.Add(48*time.Hour), now.Add(24*time.Hour), nil)
	_ = eventRepo.Create(ctx, evt)

	reportRepo := newFakeReportRepo()
	auditRepo := &fakeAuditRepo{}
	uc := app.NewSaleReportUseCase(eventRepo, reportRepo, auditRepo)

	t.Run("GetReport khi chua co bao cao tra ErrSaleReportNotFound", func(t *testing.T) {
		if _, err := uc.GetReport(ctx, evt.ID, owner, "organizer"); !errors.Is(err, domain.ErrSaleReportNotFound) {
			t.Fatalf("got %v, want ErrSaleReportNotFound", err)
		}
	})

	t.Run("SaveReport luu thanh cong va ghi audit log", func(t *testing.T) {
		saved, err := uc.SaveReport(ctx, app.SaveSaleReportInput{
			EventID:   evt.ID,
			Metrics:   json.RawMessage(`{"commerce":{"gross_revenue_cents":100000}}`),
			Narrative: "# Bao cao 6 phan\n...",
			Model:     "gemini-2.0-flash",
		})
		if err != nil {
			t.Fatalf("SaveReport err: %v", err)
		}
		if saved.ID == uuid.Nil || len(auditRepo.logs) != 1 {
			t.Fatalf("expected report ID + audit log, got id=%v logs=%d", saved.ID, len(auditRepo.logs))
		}
	})

	t.Run("GetReport kiem soat ownership organizer vs ops/moderator", func(t *testing.T) {
		if _, err := uc.GetReport(ctx, evt.ID, other, "organizer"); !errors.Is(err, domain.ErrUnauthorizedOrganizer) {
			t.Fatalf("other organizer should get ErrUnauthorizedOrganizer, got %v", err)
		}
		if rep, err := uc.GetReport(ctx, evt.ID, owner, "organizer"); err != nil || rep.Model != "gemini-2.0-flash" {
			t.Fatalf("owner organizer get failed: %v %+v", err, rep)
		}
		if _, err := uc.GetReport(ctx, evt.ID, other, "ops"); err != nil {
			t.Fatalf("ops should view any report, got %v", err)
		}
		if _, err := uc.GetReport(ctx, evt.ID, other, "moderator"); err != nil {
			t.Fatalf("moderator should view any report, got %v", err)
		}
	})

	t.Run("RequestReport kiem ownership va day job vao outbox", func(t *testing.T) {
		if _, err := uc.RequestReport(ctx, evt.ID, other, "organizer"); !errors.Is(err, domain.ErrUnauthorizedOrganizer) {
			t.Fatalf("expected ErrUnauthorizedOrganizer, got %v", err)
		}
		if _, err := uc.RequestReport(ctx, evt.ID, other, "ops"); err != nil {
			t.Fatalf("RequestReport err: %v", err)
		}
		if len(eventRepo.outbox) != 1 || eventRepo.outbox[0].RoutingKey != app.ReportRoutingKey {
			t.Fatalf("expected report outbox job, got %+v", eventRepo.outbox)
		}
	})
}
