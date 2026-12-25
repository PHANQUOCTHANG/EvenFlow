package worker

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/eventflow/eventflow/libs/go/mq"
	gatewayadapter "github.com/eventflow/eventflow/services/payment/internal/adapter/gateway"
	"github.com/eventflow/eventflow/services/payment/internal/adapter/postgres"
	"github.com/eventflow/eventflow/services/payment/internal/app"
	"github.com/eventflow/eventflow/services/payment/internal/domain"
)

// scriptedRefunder tra lan luot cac ket qua da dinh; het kich ban thi tra lo rong.
type scriptedRefunder struct {
	outs  []app.RefundCancelledEventOutput
	errs  []error
	calls []app.RefundCancelledEventInput
}

func (s *scriptedRefunder) Execute(_ context.Context, in app.RefundCancelledEventInput) (app.RefundCancelledEventOutput, error) {
	i := len(s.calls)
	s.calls = append(s.calls, in)
	var err error
	if i < len(s.errs) {
		err = s.errs[i]
	}
	if i < len(s.outs) {
		return s.outs[i], err
	}
	return app.RefundCancelledEventOutput{EventID: in.EventID}, err
}

func discardLog() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func cancelledDelivery(eventID string, attempt int) mq.Delivery {
	return mq.Delivery{
		Body:       []byte(fmt.Sprintf(`{"event_id":%q,"event_title":"Show","cancelled_at":"2026-12-17T10:00:00Z","status":"CANCELLED"}`, eventID)),
		RoutingKey: mq.EventCancelledKey,
		MessageID:  "42",
		Attempt:    attempt,
	}
}

func batch(total, refunded, failed, skipped int) app.RefundCancelledEventOutput {
	return app.RefundCancelledEventOutput{TotalOrders: total, RefundedCount: refunded, FailedCount: failed,
		SkippedCount: skipped, TotalAmount: int64(refunded) * 1000}
}

func TestEventCancelled_PayloadHongLaLoiVinhVien(t *testing.T) {
	for name, body := range map[string]string{
		"json hong":         `{`,
		"thieu event_id":    `{"status":"CANCELLED"}`,
		"event_id rong":     `{"event_id":"   "}`,
		"event_id sai dang": `{"event_id":"khong-phai-uuid"}`,
	} {
		t.Run(name, func(t *testing.T) {
			r := &scriptedRefunder{}
			err := NewEventCancelledHandler(r, discardLog()).Handle(context.Background(), mq.Delivery{Body: []byte(body), Attempt: 1})
			if !errors.Is(err, mq.ErrPermanent) {
				t.Fatalf("err = %v, muon ErrPermanent", err)
			}
			if len(r.calls) != 0 {
				t.Fatalf("khong duoc goi use case khi payload hong, da goi %d lan", len(r.calls))
			}
		})
	}
}

func TestEventCancelled_MotLoKhongLoiThiAck(t *testing.T) {
	id := uuid.NewString()
	r := &scriptedRefunder{outs: []app.RefundCancelledEventOutput{batch(3, 3, 0, 0)}}
	if err := NewEventCancelledHandler(r, discardLog()).Handle(context.Background(), cancelledDelivery(id, 1)); err != nil {
		t.Fatalf("err = %v", err)
	}
	if len(r.calls) != 1 {
		t.Fatalf("so lan goi = %d, muon 1", len(r.calls))
	}
	in := r.calls[0]
	if in.EventID != id || in.BatchSize != refundBatchSize || in.TraceID != "event-cancelled-"+id {
		t.Fatalf("input = %+v", in)
	}
}

func TestEventCancelled_SuKienKhongCoDonThiAck(t *testing.T) {
	r := &scriptedRefunder{}
	if err := NewEventCancelledHandler(r, discardLog()).Handle(context.Background(), cancelledDelivery(uuid.NewString(), 1)); err != nil {
		t.Fatalf("err = %v", err)
	}
	if len(r.calls) != 1 {
		t.Fatalf("so lan goi = %d, muon 1", len(r.calls))
	}
}

// Lo day (= batch size) thi phai goi tiep cho toi lo thieu: mot lan goi use case chi xu ly 50 don.
func TestEventCancelled_GoiTiepChoToiHetDon(t *testing.T) {
	r := &scriptedRefunder{outs: []app.RefundCancelledEventOutput{
		batch(refundBatchSize, refundBatchSize, 0, 0),
		batch(refundBatchSize, refundBatchSize-1, 0, 1),
		batch(7, 7, 0, 0),
	}}
	if err := NewEventCancelledHandler(r, discardLog()).Handle(context.Background(), cancelledDelivery(uuid.NewString(), 1)); err != nil {
		t.Fatalf("err = %v", err)
	}
	if len(r.calls) != 3 {
		t.Fatalf("so lan goi = %d, muon 3", len(r.calls))
	}
}

// Con don loi o lo cuoi: loi THUONG (retry qua hang tre), khong phai ErrPermanent.
func TestEventCancelled_ConDonLoiThiRetry(t *testing.T) {
	r := &scriptedRefunder{outs: []app.RefundCancelledEventOutput{batch(5, 3, 2, 0)}}
	err := NewEventCancelledHandler(r, discardLog()).Handle(context.Background(), cancelledDelivery(uuid.NewString(), 1))
	if err == nil || errors.Is(err, mq.ErrPermanent) {
		t.Fatalf("err = %v, muon loi retry", err)
	}
	if len(r.calls) != 1 {
		t.Fatalf("so lan goi = %d, muon 1", len(r.calls))
	}
}

// Lo day ma khong don nao tien trien (toan don REFUNDING van loi): dung ngay, khong lap vo han.
func TestEventCancelled_LoDayKhongTienTrienThiDung(t *testing.T) {
	r := &scriptedRefunder{outs: []app.RefundCancelledEventOutput{
		batch(refundBatchSize, 0, refundBatchSize, 0),
		batch(refundBatchSize, 0, refundBatchSize, 0),
	}}
	err := NewEventCancelledHandler(r, discardLog()).Handle(context.Background(), cancelledDelivery(uuid.NewString(), 2))
	if err == nil || errors.Is(err, mq.ErrPermanent) {
		t.Fatalf("err = %v, muon loi retry", err)
	}
	if len(r.calls) != 1 {
		t.Fatalf("so lan goi = %d, muon 1", len(r.calls))
	}
}

// Lo day co tien trien nhung kem don loi: van goi tiep (don loi xep cuoi), roi retry o lo cuoi.
func TestEventCancelled_LoDayCoLoiVanXuLyTiep(t *testing.T) {
	r := &scriptedRefunder{outs: []app.RefundCancelledEventOutput{
		batch(refundBatchSize, refundBatchSize-2, 2, 0),
		batch(2, 0, 2, 0),
	}}
	err := NewEventCancelledHandler(r, discardLog()).Handle(context.Background(), cancelledDelivery(uuid.NewString(), eventCancelledMaxAttempts))
	if err == nil || errors.Is(err, mq.ErrPermanent) {
		t.Fatalf("err = %v, muon loi retry", err)
	}
	if len(r.calls) != 2 {
		t.Fatalf("so lan goi = %d, muon 2", len(r.calls))
	}
}

func TestEventCancelled_LoiUseCase(t *testing.T) {
	t.Run("loi tam thoi -> retry", func(t *testing.T) {
		r := &scriptedRefunder{errs: []error{errors.New("db tam mat")}}
		err := NewEventCancelledHandler(r, discardLog()).Handle(context.Background(), cancelledDelivery(uuid.NewString(), 1))
		if err == nil || errors.Is(err, mq.ErrPermanent) {
			t.Fatalf("err = %v, muon loi retry", err)
		}
	})
	t.Run("input sai -> DLQ", func(t *testing.T) {
		r := &scriptedRefunder{errs: []error{fmt.Errorf("%w: x", domain.ErrInvalidInput)}}
		err := NewEventCancelledHandler(r, discardLog()).Handle(context.Background(), cancelledDelivery(uuid.NewString(), 1))
		if !errors.Is(err, mq.ErrPermanent) {
			t.Fatalf("err = %v, muon ErrPermanent", err)
		}
	})
}

func TestEventCancelled_VuotSoLoToiDaThiRetry(t *testing.T) {
	r := &scriptedRefunder{outs: []app.RefundCancelledEventOutput{
		batch(refundBatchSize, refundBatchSize, 0, 0),
		batch(refundBatchSize, refundBatchSize, 0, 0),
		batch(refundBatchSize, refundBatchSize, 0, 0),
	}}
	h := NewEventCancelledHandler(r, discardLog())
	h.maxRounds = 2
	err := h.Handle(context.Background(), cancelledDelivery(uuid.NewString(), 1))
	if err == nil || errors.Is(err, mq.ErrPermanent) {
		t.Fatalf("err = %v, muon loi retry", err)
	}
	if len(r.calls) != 2 {
		t.Fatalf("so lan goi = %d, muon 2", len(r.calls))
	}
}

func TestEventCancelledConsumerConfig(t *testing.T) {
	c := EventCancelledConsumerConfig()
	if c.Queue != mq.PaymentEventCancelledQueue || c.RetryExchange != mq.PaymentRetryExchange ||
		c.RetryKey != mq.PaymentEventCancelledKey || c.DeadLetterExchange != mq.PaymentDeadLetterEx ||
		c.DeadLetterKey != mq.PaymentEventCancelledKey || c.MaxAttempts != eventCancelledMaxAttempts || c.Prefetch != 1 {
		t.Fatalf("config = %+v", c)
	}
}

// Dau-cuoi voi use case that + MemoryRepository + sandbox: cong loi -> retry, don nam REFUNDING;
// cong hoi phuc -> message giao lai hoan het, khong hoan lai don da REFUNDED. Nhieu hon mot lo
// de kiem vong lap theo lo, va don cua su kien khac khong bi dong toi.
func TestEventCancelled_DauCuoiVoiUseCaseThat(t *testing.T) {
	ctx := context.Background()
	repo := postgres.NewMemoryRepository()
	eventID, otherEvent := uuid.NewString(), uuid.NewString()
	base := time.Now().Add(-time.Hour)

	const n = 7
	seed := func(ev, id string, at time.Time) {
		repo.SeedOrder(domain.OrderView{ID: id, EventID: ev, IdentityID: "user-" + id, Status: "ISSUED",
			TotalCents: 100000, Currency: "VND", CreatedAt: at})
		repo.SeedPayment(domain.Payment{ID: "pay-" + id, OrderID: id, Provider: domain.ProviderSandbox,
			ProviderTxnID: "txn-" + id, AmountCents: 100000, Currency: "VND", Status: domain.StatusSucceeded})
	}
	for i := 0; i < n; i++ {
		seed(eventID, fmt.Sprintf("ord-%d", i), base.Add(time.Duration(i)*time.Minute))
	}
	seed(otherEvent, "ord-other", base)

	sbx := gatewayadapter.NewSandboxGateway(gatewayadapter.SandboxModeFail)
	registry := gatewayadapter.NewRegistry(domain.ProviderSandbox, []string{"sandbox"})
	registry.Register(sbx)
	uc := app.NewRefundCancelledEventUseCase(repo, registry, nil, discardLog())
	h := NewEventCancelledHandler(uc, discardLog())
	h.batchSize = 3 // 7 don -> 3 lo

	status := func(i int) string {
		o, _ := repo.GetOrder(ctx, fmt.Sprintf("ord-%d", i))
		return o.Status
	}

	// Cong chet: lo dau loi toan bo -> dung ngay (khong goi cong cho moi don con lai), retry.
	err := h.Handle(ctx, cancelledDelivery(eventID, 1))
	if err == nil || errors.Is(err, mq.ErrPermanent) {
		t.Fatalf("cong loi: err = %v, muon loi retry", err)
	}
	for i := 0; i < n; i++ {
		want := "ISSUED"
		if i < 3 {
			want = "REFUNDING"
		}
		if got := status(i); got != want {
			t.Fatalf("cong loi lan 1: don %d status = %s, muon %s", i, got, want)
		}
	}

	// Lan giao lai van loi: don REFUNDING xep cuoi nen lo tiep theo la cac don CHUA thu.
	if err := h.Handle(ctx, cancelledDelivery(eventID, 2)); err == nil {
		t.Fatal("cong loi lan 2: muon loi retry")
	}
	for i := 0; i < n; i++ {
		want := "ISSUED"
		if i < 6 {
			want = "REFUNDING"
		}
		if got := status(i); got != want {
			t.Fatalf("cong loi lan 2: don %d status = %s, muon %s", i, got, want)
		}
	}

	sbx.SetMode(gatewayadapter.SandboxModeSuccess)
	if err := h.Handle(ctx, cancelledDelivery(eventID, 2)); err != nil {
		t.Fatalf("cong hoi phuc: err = %v", err)
	}
	for i := 0; i < n; i++ {
		if o, _ := repo.GetOrder(ctx, fmt.Sprintf("ord-%d", i)); o.Status != "REFUNDED" {
			t.Fatalf("don %d status = %s, muon REFUNDED", i, o.Status)
		}
	}
	if o, _ := repo.GetOrder(ctx, "ord-other"); o.Status != "ISSUED" {
		t.Fatalf("don cua su kien khac bi dong toi: %s", o.Status)
	}

	// Giao lap (at-least-once): khong con don nao de hoan, ack ngay.
	if err := h.Handle(ctx, cancelledDelivery(eventID, 1)); err != nil {
		t.Fatalf("giao lap: err = %v", err)
	}

	// Moi don dung MOT payment.refunded (notification gui dung mot email hoan tien).
	refundedEvents := 0
	for _, e := range repo.GetOutboxEvents() {
		if e["routing_key"] == "payment.refunded" {
			refundedEvents++
		}
	}
	if refundedEvents != n {
		t.Fatalf("so payment.refunded = %d, muon %d", refundedEvents, n)
	}
}
