package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/eventflow/eventflow/services/event/internal/domain"
	"github.com/eventflow/eventflow/services/event/internal/port"
	"github.com/google/uuid"
)

// SaveSaleReportInput payload ai-worker gui ve sau khi sinh xong bao cao 6 phan (EV-168).
type SaveSaleReportInput struct {
	EventID     uuid.UUID
	Metrics     json.RawMessage
	Narrative   string
	Model       string
	GeneratedAt time.Time
}

// SaleReportUseCase quan ly tong hop so lieu SQL, luu va doc bao cao sau ban.
type SaleReportUseCase interface {
	ComputeMetrics(ctx context.Context, eventID uuid.UUID) (*domain.PostSaleMetrics, error)
	SaveReport(ctx context.Context, input SaveSaleReportInput) (*domain.SaleReport, error)
	GetReport(ctx context.Context, eventID, callerID uuid.UUID, callerRole string) (*domain.SaleReport, error)
	RequestReport(ctx context.Context, eventID, callerID uuid.UUID, callerRole string) (*domain.Event, error)
}

type saleReportUseCase struct {
	eventRepo  port.EventRepository
	reportRepo port.ReportRepository
	auditRepo  port.AuditLogRepository
}

// NewSaleReportUseCase tao SaleReportUseCase.
func NewSaleReportUseCase(
	eventRepo port.EventRepository,
	reportRepo port.ReportRepository,
	auditRepo port.AuditLogRepository,
) SaleReportUseCase {
	return &saleReportUseCase{
		eventRepo:  eventRepo,
		reportRepo: reportRepo,
		auditRepo:  auditRepo,
	}
}

func (uc *saleReportUseCase) ComputeMetrics(ctx context.Context, eventID uuid.UUID) (*domain.PostSaleMetrics, error) {
	if uc == nil || uc.reportRepo == nil {
		return nil, errors.New("report repository not configured")
	}
	return uc.reportRepo.ComputePostSaleMetrics(ctx, eventID)
}

func (uc *saleReportUseCase) SaveReport(ctx context.Context, input SaveSaleReportInput) (*domain.SaleReport, error) {
	if _, err := uc.eventRepo.GetByID(ctx, input.EventID); err != nil {
		return nil, err
	}
	if len(input.Metrics) == 0 {
		input.Metrics = json.RawMessage(`{}`)
	}
	genAt := input.GeneratedAt.UTC()
	if genAt.IsZero() {
		genAt = time.Now().UTC()
	}

	rep := &domain.SaleReport{
		ID:          uuid.New(),
		EventID:     input.EventID,
		Metrics:     input.Metrics,
		Narrative:   strings.TrimSpace(input.Narrative),
		Model:       strings.TrimSpace(input.Model),
		GeneratedAt: genAt,
	}
	if err := uc.reportRepo.SaveReport(ctx, rep); err != nil {
		return nil, err
	}

	if uc.auditRepo != nil {
		actor := "ai-worker"
		reason := fmt.Sprintf("post-sale report generated (model=%s)", rep.Model)
		_ = uc.auditRepo.Create(ctx, &domain.AuditLog{
			ActorType: "ai",
			ActorID:   &actor,
			Action:    "event.sale_report_generated",
			Subject:   fmt.Sprintf("event:%s", input.EventID),
			Reason:    &reason,
			CreatedAt: genAt,
		})
	}

	return rep, nil
}

func (uc *saleReportUseCase) GetReport(
	ctx context.Context,
	eventID, callerID uuid.UUID,
	callerRole string,
) (*domain.SaleReport, error) {
	evt, err := uc.eventRepo.GetByID(ctx, eventID)
	if err != nil {
		return nil, err
	}
	if callerRole == "organizer" && evt.OrganizerID != callerID {
		return nil, domain.ErrUnauthorizedOrganizer
	}
	return uc.reportRepo.GetLatestReportByEventID(ctx, eventID)
}

func (uc *saleReportUseCase) RequestReport(
	ctx context.Context,
	eventID, callerID uuid.UUID,
	callerRole string,
) (*domain.Event, error) {
	evt, err := uc.eventRepo.GetByID(ctx, eventID)
	if err != nil {
		return nil, err
	}
	if callerRole == "organizer" && evt.OrganizerID != callerID {
		return nil, domain.ErrUnauthorizedOrganizer
	}

	now := time.Now().UTC()
	msg := ReportJobMessage(evt, now, uuid.New(), callerRole+":"+callerID.String())
	if err := uc.eventRepo.UpdateWithOutbox(ctx, evt, msg); err != nil {
		return nil, err
	}
	return evt, nil
}
