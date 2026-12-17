package worker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"github.com/google/uuid"

	"github.com/eventflow/eventflow/libs/go/mq"
	"github.com/eventflow/eventflow/services/payment/internal/app"
	"github.com/eventflow/eventflow/services/payment/internal/domain"
)

// EventRefunder la use case hoan tien su kien bi huy (app.RefundCancelledEventUseCase). Moi lan goi
// xu ly MOT lo don (PAID/ISSUED truoc, REFUNDING sau) va idempotent theo don: don da REFUNDED khong
// bi goi cong thanh toan lan nua.
type EventRefunder interface {
	Execute(ctx context.Context, in app.RefundCancelledEventInput) (app.RefundCancelledEventOutput, error)
}

const (
	// refundBatchSize la so don moi lan goi use case (khop mac dinh cua use case, AC-1).
	refundBatchSize = 50
	// maxRefundRounds chan vong lap: 1000 lo x 50 = 50.000 don cho mot su kien. Vuot qua thi
	// tra loi de message quay lai hang tre va lam tiep o lan sau (moi lan deu co tien trien).
	maxRefundRounds = 1000
	// eventCancelledMaxAttempts: 6 lan, hang tre 60 giay -> khoang 5 phut cho cong thanh toan
	// hoi phuc truoc khi message vao payment.dlq.
	eventCancelledMaxAttempts = 6
)

// eventCancelledPayload la phan cua payload event.cancelled (event-service,
// app.EventCancelledMessage) ma payment can.
type eventCancelledPayload struct {
	EventID string `json:"event_id"`
	Reason  string `json:"reason"`
}

// EventCancelledHandler hoan tien moi don da thanh toan khi nhan event.cancelled (EV-154 / EVF-74).
// Dung lam mq.Handler.
type EventCancelledHandler struct {
	refunder  EventRefunder
	log       *slog.Logger
	batchSize int
	maxRounds int
}

// NewEventCancelledHandler tao handler.
func NewEventCancelledHandler(refunder EventRefunder, log *slog.Logger) *EventCancelledHandler {
	return &EventCancelledHandler{refunder: refunder, log: log, batchSize: refundBatchSize, maxRounds: maxRefundRounds}
}

// Handle goi use case theo lo cho toi khi het don can hoan.
//
// Loi vinh vien (vao DLQ, khong retry): payload hong, thieu hoac sai event_id. Con don hoan tien
// that bai (cong thanh toan tam loi) thi tra loi thuong: message qua hang tre roi chay lai, cac don
// da REFUNDED duoc bo qua nen chay lai an toan. Het luot thi message vao payment.dlq va cac don
// loi nam o REFUNDING cho Ops goi POST /v1/events/{eventID}/refund.
func (h *EventCancelledHandler) Handle(ctx context.Context, d mq.Delivery) error {
	var p eventCancelledPayload
	if err := json.Unmarshal(d.Body, &p); err != nil {
		return fmt.Errorf("%w: payload event.cancelled hong: %w", mq.ErrPermanent, err)
	}
	eventID := strings.TrimSpace(p.EventID)
	if _, err := uuid.Parse(eventID); err != nil {
		return fmt.Errorf("%w: event.cancelled co event_id khong hop le %q", mq.ErrPermanent, eventID)
	}

	in := app.RefundCancelledEventInput{
		EventID:   eventID,
		Reason:    strings.TrimSpace(p.Reason),
		TraceID:   "event-cancelled-" + eventID,
		BatchSize: h.batchSize,
	}

	var refunded, skipped int
	var amount int64
	for round := 1; round <= h.maxRounds; round++ {
		out, err := h.refunder.Execute(ctx, in)
		if err != nil {
			if errors.Is(err, domain.ErrInvalidInput) {
				return fmt.Errorf("%w: %w", mq.ErrPermanent, err)
			}
			return fmt.Errorf("hoan tien su kien %s: %w", eventID, err)
		}
		refunded += out.RefundedCount
		skipped += out.SkippedCount
		amount += out.TotalAmount

		lastBatch := out.TotalOrders < h.batchSize
		progress := out.RefundedCount + out.SkippedCount
		switch {
		case lastBatch && out.FailedCount == 0:
			h.log.Info("da hoan tien xong su kien bi huy",
				"event_id", eventID, "so_don_hoan", refunded, "so_don_bo_qua", skipped,
				"tong_tien", amount, "so_lo", round, "message_id", d.MessageID, "lan_thu", d.Attempt)
			return nil
		case lastBatch, progress == 0:
			// Chi con don loi (lo cuoi, hoac lo day toan don REFUNDING van loi): goi tiep ngay
			// cung khong khac, de hang tre cho cong thanh toan hoi phuc.
			return h.remainingFailed(eventID, out.FailedCount, refunded, d)
		}
	}
	return fmt.Errorf("hoan tien su kien %s: chua xong sau %d lo, se chay tiep", eventID, h.maxRounds)
}

func (h *EventCancelledHandler) remainingFailed(eventID string, failed, refunded int, d mq.Delivery) error {
	args := []any{"event_id", eventID, "so_don_loi", failed, "so_don_da_hoan", refunded,
		"message_id", d.MessageID, "lan_thu", d.Attempt}
	if d.Attempt >= eventCancelledMaxAttempts {
		h.log.Error("het luot tu dong hoan tien, can Ops goi POST /v1/events/{eventID}/refund", args...)
	} else {
		h.log.Warn("con don hoan tien that bai, se thu lai", args...)
	}
	return fmt.Errorf("su kien %s con %d don hoan tien that bai", eventID, failed)
}

// EventCancelledConsumerConfig la cau hinh mq.Consume cho hang payment.event-cancelled.q.
// Prefetch 1: moi message la ca mot su kien (co the hang nghin don), khong giu message khac cho.
func EventCancelledConsumerConfig() mq.ConsumerConfig {
	return mq.ConsumerConfig{
		Queue:              mq.PaymentEventCancelledQueue,
		MaxAttempts:        eventCancelledMaxAttempts,
		RetryExchange:      mq.PaymentRetryExchange,
		RetryKey:           mq.PaymentEventCancelledKey,
		DeadLetterExchange: mq.PaymentDeadLetterEx,
		DeadLetterKey:      mq.PaymentEventCancelledKey,
		Prefetch:           1,
	}
}
