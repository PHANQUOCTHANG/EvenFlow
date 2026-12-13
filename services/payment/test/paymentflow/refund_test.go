//go:build integration

// Hoan tien khi su kien bi huy (EV-154) tren Postgres THAT, qua chinh use case RefundCancelledEvent va
// adapter cong thanh toan production.
//
// Bang test case tuong ung: docs/kiem-thu/test-cases-payment.md (TC-PM-16 .. TC-PM-21).
package paymentflow

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"

	gw "github.com/eventflow/eventflow/services/payment/internal/adapter/gateway"
	"github.com/eventflow/eventflow/services/payment/internal/app"
	"github.com/eventflow/eventflow/services/payment/internal/domain"
	"github.com/eventflow/eventflow/services/payment/internal/port"
)

// paidOrder giu qty ve, khoi tao thanh toan sandbox va nhan webhook thanh cong: don PAID.
func (e *env) paidOrder(t *testing.T, eventID, ticketTypeID string, qty int) (order, app.InitiatePaymentOutput) {
	t.Helper()
	o := e.seedHeldOrder(t, eventID, ticketTypeID, qty)
	pay := e.initiate(t, o, domain.ProviderSandbox)
	if _, err := e.webhook(domain.ProviderSandbox, sandboxCallback(o, pay, "SUCCESS")); err != nil {
		t.Fatalf("webhook thanh toan: %v", err)
	}
	e.requirePaid(t, o.ID)
	return o, pay
}

// issueTickets mo phong ticketing phat ve: tao qty ve ISSUED, don sang ISSUED.
func (e *env) issueTickets(t *testing.T, o order) {
	t.Helper()
	for range o.Qty {
		e.exec(t, `INSERT INTO tickets (order_id, ticket_type_id, jti, qr_sig) VALUES ($1, $2, $3, 'sig')`,
			o.ID, o.TicketTypeID, uuid.NewString())
	}
	e.exec(t, `UPDATE orders SET status = 'ISSUED' WHERE id = $1`, o.ID)
}

func (e *env) cancelEvent(t *testing.T, eventID string) {
	t.Helper()
	e.exec(t, `UPDATE events SET status = 'CANCELLED' WHERE id = $1`, eventID)
}

func (e *env) refund(t *testing.T, reg port.GatewayRegistry, eventID string, batch int) app.RefundCancelledEventOutput {
	t.Helper()
	out, err := e.refundErr(reg, eventID, batch)
	if err != nil {
		t.Fatalf("hoan tien su kien %s: %v", eventID, err)
	}
	return out
}

func (e *env) refundErr(reg port.GatewayRegistry, eventID string, batch int) (app.RefundCancelledEventOutput, error) {
	return app.NewRefundCancelledEventUseCase(e.repo, reg, port.SystemClock{}, e.log).
		Execute(e.ctx, app.RefundCancelledEventInput{EventID: eventID, Reason: "BTC huy su kien", BatchSize: batch})
}

// requireRefunded kiem don REFUNDED, payment REFUNDED mang refund_txn_id, khong con ve hieu luc va dung
// mot outbox payment.refunded.
func (e *env) requireRefunded(t *testing.T, o order) {
	t.Helper()
	if s := e.status(t, o.ID); s != "REFUNDED" {
		t.Fatalf("don %s: trang thai %s, muon REFUNDED", o.ID, s)
	}
	if got := e.str(t, `SELECT string_agg(status || '/' || COALESCE(raw_payload->>'refund_txn_id', '-'), ',')
		FROM payments WHERE order_id = $1`, o.ID); got == "" || got[:9] != "REFUNDED/" || got[9:] == "-" {
		t.Fatalf("don %s: payments = %s, muon REFUNDED kem refund_txn_id", o.ID, got)
	}
	if n := e.int(t, `SELECT count(*)::int FROM tickets WHERE order_id = $1 AND status <> 'REFUNDED'`, o.ID); n != 0 {
		t.Fatalf("don %s: con %d ve chua REFUNDED", o.ID, n)
	}
	if n := e.outbox(t, o.ID, "payment.refunded"); n != 1 {
		t.Fatalf("don %s: outbox payment.refunded = %d, muon 1", o.ID, n)
	}
}

// requireNotRefunded kiem tien CHUA duoc ghi la da hoan: payment van SUCCEEDED, khong co outbox.
func (e *env) requireNotRefunded(t *testing.T, o order, wantOrder string) {
	t.Helper()
	if s := e.status(t, o.ID); s != wantOrder {
		t.Errorf("don %s: trang thai %s, muon %s", o.ID, s, wantOrder)
	}
	if got := e.str(t, `SELECT string_agg(status, ',') FROM payments WHERE order_id = $1`, o.ID); got != "SUCCEEDED" {
		t.Errorf("don %s: payments = %s, muon SUCCEEDED (tien chua hoan)", o.ID, got)
	}
	if n := e.outbox(t, o.ID, "payment.refunded"); n != 0 {
		t.Errorf("don %s: outbox payment.refunded = %d, muon 0", o.ID, n)
	}
}

// TC-PM-16: su kien bi huy -> moi don da thanh toan (PAID va ISSUED) duoc hoan dung mot lan: don,
// payment, ve sang REFUNDED, mot outbox payment.refunded. Chay lai la no-op.
func TestHoanTien_SuKienHuyHoanMoiDonMotLan(t *testing.T) {
	e := setup(t)
	ev, tt := e.seedEvent(t)
	paid, _ := e.paidOrder(t, ev, tt, 1)
	issued, _ := e.paidOrder(t, ev, tt, 2)
	e.issueTickets(t, issued)
	e.cancelEvent(t, ev)

	out := e.refund(t, e.registry, ev, 50)
	if out.RefundedCount != 2 || out.FailedCount != 0 || out.TotalAmount != price*3 {
		t.Fatalf("ket qua = refunded %d, failed %d, tong %d; muon 2, 0, %d", out.RefundedCount, out.FailedCount, out.TotalAmount, price*3)
	}
	e.requireRefunded(t, paid)
	e.requireRefunded(t, issued)

	again := e.refund(t, e.registry, ev, 50)
	if again.RefundedCount != 0 {
		t.Fatalf("chay lai hoan them %d don", again.RefundedCount)
	}
	e.requireRefunded(t, paid)
	e.requireRefunded(t, issued)
}

// TC-PM-17: cong tu choi hoan mot don -> don do o REFUNDING, payment van SUCCEEDED, ghi loi; don khac
// van duoc hoan. Khi cong nhan lai, chay lai hoan not don con thieu.
func TestHoanTien_CongTuChoiGiuRefundingRoiThuLai(t *testing.T) {
	e := setup(t)
	ev, tt := e.seedEvent(t)
	bad, _ := e.paidOrder(t, ev, tt, 1)
	good, _ := e.paidOrder(t, ev, tt, 1)
	e.cancelEvent(t, ev)
	e.sandbox.SetRefundStatus(bad.ID, domain.StatusFailed)

	out := e.refund(t, e.registry, ev, 50)
	if out.RefundedCount != 1 || out.FailedCount != 1 {
		t.Fatalf("ket qua = refunded %d, failed %d; muon 1, 1", out.RefundedCount, out.FailedCount)
	}
	e.requireRefunded(t, good)
	e.requireNotRefunded(t, bad, "REFUNDING")
	if s := e.str(t, `SELECT COALESCE(raw_payload->>'refund_last_error', '') FROM payments WHERE order_id = $1`, bad.ID); s == "" {
		t.Error("khong ghi refund_last_error cho don bi cong tu choi")
	}

	e.sandbox.SetRefundStatus(bad.ID, domain.StatusRefunded)
	e.refund(t, e.registry, ev, 50)
	e.requireRefunded(t, bad)
	e.requireRefunded(t, good)
}

// countingGateway dem so lan goi RefundPayment theo don va lam cham moi lan goi nhu cong that.
type countingGateway struct {
	*gw.SandboxGateway
	delay time.Duration
	mu    sync.Mutex
	calls map[string]int
}

func (c *countingGateway) RefundPayment(ctx context.Context, req domain.PaymentRefundRequest) (domain.PaymentRefundResult, error) {
	c.mu.Lock()
	c.calls[req.OrderID]++
	c.mu.Unlock()
	time.Sleep(c.delay)
	return c.SandboxGateway.RefundPayment(ctx, req)
}

// TC-PM-18: hai lan kich hoat hoan tien chay cung luc (ops bam lai, retry cua HTTP client) -> moi don
// chi duoc yeu cau cong hoan tien MOT lan. DB idempotent khong du: tien bi hoan hai lan o phia cong.
func TestHoanTien_ChayDongThoiKhongHoanHaiLan(t *testing.T) {
	e := setup(t)
	ev, tt := e.seedEvent(t)
	a, _ := e.paidOrder(t, ev, tt, 1)
	b, _ := e.paidOrder(t, ev, tt, 1)
	e.cancelEvent(t, ev)

	cg := &countingGateway{SandboxGateway: gw.NewSandboxGateway(gw.SandboxModeSuccess), delay: 50 * time.Millisecond,
		calls: map[string]int{}}
	reg := gw.NewRegistry(domain.ProviderSandbox, []string{"sandbox"})
	reg.Register(cg)

	const n = 5
	var wg sync.WaitGroup
	var failed atomic.Int32
	start := make(chan struct{})
	for range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			if _, err := e.refundErr(reg, ev, 50); err != nil {
				failed.Add(1)
			}
		}()
	}
	close(start)
	wg.Wait()
	if failed.Load() != 0 {
		t.Fatalf("%d lan chay bi loi", failed.Load())
	}
	e.requireRefunded(t, a)
	e.requireRefunded(t, b)
	for _, o := range []order{a, b} {
		if c := cg.calls[o.ID]; c != 1 {
			t.Errorf("don %s: cong bi goi hoan tien %d lan, muon 1", o.ID, c)
		}
	}
}

// TC-PM-19: su kien CHUA bi huy (ON_SALE) -> khong duoc hoan don nao. Endpoint chi nhan event_id, nen
// goi nham id (hoac goi truoc khi event service huy xong) se hoan sach mot su kien dang ban.
func TestHoanTien_KhongHoanSuKienChuaHuy(t *testing.T) {
	e := setup(t)
	ev, tt := e.seedEvent(t)
	o, _ := e.paidOrder(t, ev, tt, 1)

	out, err := e.refundErr(e.registry, ev, 50)
	if !errors.Is(err, domain.ErrEventNotCancelled) {
		t.Errorf("su kien ON_SALE: err = %v, hoan %d don; muon ErrEventNotCancelled", err, out.RefundedCount)
	}
	e.requireNotRefunded(t, o, "PAID")
}

// TC-PM-20: don tra qua VNPay / MoMo -> adapter chua goi API hoan tien that (VNPay refund, MoMo
// /v2/gateway/api/refund) thi KHONG duoc ghi REFUNDED: khach chua nhan lai tien. Don phai o REFUNDING,
// bao loi de ops xu ly.
func TestHoanTien_VNPayMoMoKhongGhiHoanKhiChuaGoiCong(t *testing.T) {
	cases := []struct {
		name     string
		provider domain.Provider
		ipn      func(*testing.T, order, app.InitiatePaymentOutput) map[string]string
	}{
		{"vnpay", domain.ProviderVNPay, func(t *testing.T, _ order, p app.InitiatePaymentOutput) map[string]string {
			return vnpayIPN(t, p, price, gwTxn("14000020"))
		}},
		{"momo", domain.ProviderMoMo, func(_ *testing.T, o order, p app.InitiatePaymentOutput) map[string]string {
			return momoIPN(o, p, price, gwTxn("4100000020"))
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := setup(t)
			ev, tt := e.seedEvent(t)
			o := e.seedHeldOrder(t, ev, tt, 1)
			pay := e.initiate(t, o, tc.provider)
			if _, err := e.webhook(tc.provider, tc.ipn(t, o, pay)); err != nil {
				t.Fatalf("IPN: %v", err)
			}
			e.requirePaid(t, o.ID)
			e.cancelEvent(t, ev)

			out := e.refund(t, e.registry, ev, 50)
			if out.RefundedCount != 0 || out.FailedCount != 1 {
				t.Errorf("ket qua = refunded %d, failed %d; muon 0, 1", out.RefundedCount, out.FailedCount)
			}
			e.requireNotRefunded(t, o, "REFUNDING")
		})
	}
}

// TC-PM-21: don bi cong tu choi lien tuc khong duoc chan cac don khac: lo 2 don, 2 don dau luon loi ->
// sau vai lan chay, don thu 3 van phai duoc hoan.
func TestHoanTien_DonLoiKhongChanDonSau(t *testing.T) {
	e := setup(t)
	ev, tt := e.seedEvent(t)
	var orders []order
	for i := range 3 {
		o, _ := e.paidOrder(t, ev, tt, 1)
		e.exec(t, `UPDATE orders SET created_at = now() - make_interval(mins => $2) WHERE id = $1`, o.ID, 10-i)
		orders = append(orders, o)
	}
	e.cancelEvent(t, ev)
	e.sandbox.SetRefundStatus(orders[0].ID, domain.StatusFailed)
	e.sandbox.SetRefundStatus(orders[1].ID, domain.StatusFailed)

	for range 3 {
		e.refund(t, e.registry, ev, 2)
	}
	e.requireRefunded(t, orders[2])
}
