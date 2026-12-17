//go:build integration

package postgres_test

import (
	"context"
	"testing"
	"time"

	"github.com/eventflow/eventflow/services/payment/internal/domain"
)

func (e *pgEnv) cancelEvent(t *testing.T, cancelledAgo string) {
	t.Helper()
	mustExec(t, e.pool, context.Background(),
		`UPDATE events SET status = 'CANCELLED', updated_at = now() - $2::interval WHERE id = $1`, e.evID, cancelledAgo)
}

// EV-154: GetOrder mang trang thai su kien de use case khoi tao chan su kien da huy.
func TestEV154_PG_GetOrder_TrangThaiSuKien(t *testing.T) {
	e := newPGEnv(t)
	oid := e.order(t, "HELD")
	o, err := e.repo.GetOrder(context.Background(), oid)
	if err != nil || o.IsEventCancelled() || o.EventStatus == "" {
		t.Fatalf("truoc huy: %+v err=%v", o, err)
	}
	e.cancelEvent(t, "0 seconds")
	if o, err = e.repo.GetOrder(context.Background(), oid); err != nil || !o.IsEventCancelled() {
		t.Fatalf("sau huy: %+v err=%v", o, err)
	}
}

// EV-154: tien ve cho su kien da huy -> don REFUNDING, payment SUCCEEDED, khong order.paid; webhook lap no-op.
func TestEV154_PG_SuccessTx_SuKienDaHuy(t *testing.T) {
	e := newPGEnv(t)
	ctx := context.Background()
	for _, st := range []string{"HELD", "PAYMENT_PENDING"} {
		oid := e.order(t, st)
		e.cancelEvent(t, "0 seconds")
		txn := "txn-cancel-" + st
		res, err := e.repo.ProcessPaymentSuccessTx(ctx, pgParams(oid, txn, domain.StatusSucceeded, pgTotal))
		if err != nil || !res.Success || !res.RefundRequired || res.AlreadyDone {
			t.Fatalf("[%s] res=%+v err=%v", st, res, err)
		}
		if got := e.orderStatus(t, oid); got != "REFUNDING" {
			t.Errorf("[%s] don = %s, mong REFUNDING", st, got)
		}
		if got := e.paymentStatus(t, oid); got != "SUCCEEDED" {
			t.Errorf("[%s] payment = %s, mong SUCCEEDED", st, got)
		}
		if n := e.outboxCount(t, oid); n != 0 {
			t.Errorf("[%s] khong duoc ghi order.paid, co %d", st, n)
		}
		res2, err := e.repo.ProcessPaymentSuccessTx(ctx, pgParams(oid, txn, domain.StatusSucceeded, pgTotal))
		if err != nil || !res2.AlreadyDone {
			t.Errorf("[%s] webhook lap: res=%+v err=%v", st, res2, err)
		}
	}
}

// Su kien chua huy: hanh vi cu giu nguyen (PAID + order.paid).
func TestEV154_PG_SuccessTx_SuKienConBan_VanPaid(t *testing.T) {
	e := newPGEnv(t)
	oid := e.order(t, "PAYMENT_PENDING")
	res, err := e.repo.ProcessPaymentSuccessTx(context.Background(), pgParams(oid, "txn-live", domain.StatusSucceeded, pgTotal))
	if err != nil || res.RefundRequired || e.orderStatus(t, oid) != "PAID" || e.outboxCount(t, oid) != 1 {
		t.Fatalf("res=%+v err=%v status=%s outbox=%d", res, err, e.orderStatus(t, oid), e.outboxCount(t, oid))
	}
}

// Sweeper chi nhan su kien huy it nhat 10 phut va con don PAID/ISSUED/REFUNDING.
func TestEV154_PG_ListCancelledEventsWithRefundableOrders(t *testing.T) {
	ctx := context.Background()

	fresh := newPGEnv(t)
	fresh.order(t, "PAID")
	fresh.cancelEvent(t, "1 minute")

	old := newPGEnv(t)
	old.order(t, "REFUNDING")
	old.cancelEvent(t, "11 minutes")

	done := newPGEnv(t)
	done.order(t, "REFUNDED")
	done.order(t, "CANCELLED")
	done.cancelEvent(t, "1 hour")

	live := newPGEnv(t)
	live.order(t, "PAID")

	ids, err := old.repo.ListCancelledEventsWithRefundableOrders(ctx, 1000)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]bool{}
	for _, id := range ids {
		got[id] = true
	}
	if !got[old.evID] {
		t.Errorf("thieu su kien huy 11 phut con don REFUNDING")
	}
	for name, env := range map[string]*pgEnv{"vua huy": fresh, "het don": done, "chua huy": live} {
		if got[env.evID] {
			t.Errorf("khong duoc lay su kien %s", name)
		}
	}
}

// Race huy/thanh toan: lenh huy (event-service) dang mo transaction thi webhook thanh cong toi. Nho
// SELECT ... FOR SHARE, payment phai CHO lenh huy commit roi thay CANCELLED -> REFUNDING. Doc thuong
// (READ COMMITTED) se thay trang thai cu va ghi PAID + order.paid ngay sau khi consumer da quet.
func TestEV154_PG_SuccessTx_ChoLenhHuyDangMo(t *testing.T) {
	e := newPGEnv(t)
	ctx := context.Background()
	oid := e.order(t, "PAYMENT_PENDING")

	cancelTx, err := e.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cancelTx.Rollback(ctx) }()
	if _, err := cancelTx.Exec(ctx, `UPDATE events SET status = 'CANCELLED', updated_at = now() WHERE id = $1`, e.evID); err != nil {
		t.Fatal(err)
	}

	type out struct {
		res domain.WebhookProcessResult
		err error
	}
	done := make(chan out, 1)
	go func() {
		r, err := e.repo.ProcessPaymentSuccessTx(ctx, pgParams(oid, "txn-race", domain.StatusSucceeded, pgTotal))
		done <- out{r, err}
	}()

	select {
	case o := <-done:
		t.Fatalf("payment khong cho lenh huy dang mo: res=%+v err=%v", o.res, o.err)
	case <-time.After(500 * time.Millisecond):
	}
	if err := cancelTx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	select {
	case o := <-done:
		if o.err != nil || !o.res.RefundRequired {
			t.Fatalf("sau khi huy commit: res=%+v err=%v", o.res, o.err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("payment bi treo sau khi lenh huy commit")
	}
	if got := e.orderStatus(t, oid); got != "REFUNDING" || e.outboxCount(t, oid) != 0 {
		t.Fatalf("don = %s outbox = %d, mong REFUNDING va 0", got, e.outboxCount(t, oid))
	}
}

// EV-154 muc 1: ma hoan cua cong ghi truoc transaction REFUNDED; lan gianh lease sau tra lai ma do de ben goi
// chi ghi DB. Don da REFUNDED thi khong ghi de.
func TestEV154_PG_RecordRefundGatewaySuccess(t *testing.T) {
	e := newPGEnv(t)
	ctx := context.Background()
	oid := e.order(t, "ISSUED")
	if txn, err := e.repo.MarkOrderRefundingTx(ctx, oid); err != nil || txn != "" {
		t.Fatalf("gianh lan 1: txn=%q err=%v", txn, err)
	}
	if err := e.repo.RecordRefundGatewaySuccess(ctx, oid, "rf-123"); err != nil {
		t.Fatalf("RecordRefundGatewaySuccess: %v", err)
	}
	// Transaction REFUNDED loi -> lease het han -> ben khac gianh lai va thay ma hoan.
	mustExec(t, e.pool, ctx, `UPDATE orders SET refund_claimed_until = now() - interval '1 second' WHERE id = $1`, oid)
	if txn, err := e.repo.MarkOrderRefundingTx(ctx, oid); err != nil || txn != "rf-123" {
		t.Fatalf("gianh lan 2: txn=%q err=%v, muon rf-123", txn, err)
	}

	done := e.order(t, "REFUNDED")
	if err := e.repo.RecordRefundGatewaySuccess(ctx, done, "rf-x"); err != nil {
		t.Fatalf("don REFUNDED: %v", err)
	}
	var got *string
	if err := e.pool.QueryRow(ctx, `SELECT refund_gateway_txn_id FROM orders WHERE id = $1`, done).Scan(&got); err != nil || got != nil {
		t.Fatalf("don REFUNDED bi ghi ma hoan: %v err=%v", got, err)
	}
}

// EV-154 muc 2: moi lan cong tu choi tang refund_attempts va dat moc thu lai gian dan (2, 4, ... toi da 60 phut).
func TestEV154_PG_ProcessRefundFailedTx_GianDan(t *testing.T) {
	e := newPGEnv(t)
	ctx := context.Background()
	oid := e.order(t, "REFUNDING")
	for i, want := range []float64{2, 4, 8, 16, 32, 60, 60} {
		if err := e.repo.ProcessRefundFailedTx(ctx, oid, "", "cong tu choi"); err != nil {
			t.Fatalf("lan %d: %v", i+1, err)
		}
		var attempts int
		var minutes float64
		if err := e.pool.QueryRow(ctx, `SELECT refund_attempts, EXTRACT(EPOCH FROM refund_retry_after - now()) / 60 FROM orders WHERE id = $1`,
			oid).Scan(&attempts, &minutes); err != nil {
			t.Fatalf("doc: %v", err)
		}
		if attempts != i+1 || minutes < want-0.1 || minutes > want+0.1 {
			t.Fatalf("lan %d: attempts=%d cho %.2f phut, muon %d va %.0f phut", i+1, attempts, minutes, i+1, want)
		}
	}
}

// EV-154 muc 2: sweeper bo qua su kien chi con don dang cho moc thu lai hoac da het luot tu dong; danh sach
// don xep don het luot va don dang cho sau don REFUNDING moi.
func TestEV154_PG_SweeperBoQuaDonChoThuLaiVaHetLuot(t *testing.T) {
	e := newPGEnv(t)
	ctx := context.Background()
	e.cancelEvent(t, "1 hour")
	waiting := e.order(t, "REFUNDING")
	exhausted := e.order(t, "REFUNDING")
	mustExec(t, e.pool, ctx, `UPDATE orders SET refund_attempts = 1, refund_retry_after = now() + interval '5 minutes' WHERE id = $1`, waiting)
	mustExec(t, e.pool, ctx, `UPDATE orders SET refund_attempts = $2 WHERE id = $1`, exhausted, domain.MaxAutoRefundAttempts)

	contains := func() bool {
		ids, err := e.repo.ListCancelledEventsWithRefundableOrders(ctx, 1000)
		if err != nil {
			t.Fatalf("List: %v", err)
		}
		for _, id := range ids {
			if id == e.evID {
				return true
			}
		}
		return false
	}
	if contains() {
		t.Fatal("su kien chi con don dang cho/het luot khong duoc liet ke cho sweeper")
	}

	fresh := e.order(t, "REFUNDING") // thanh toan muon, chua thu lan nao
	if !contains() {
		t.Fatal("su kien co don REFUNDING moi phai duoc liet ke")
	}
	orders, err := e.repo.GetPaidOrdersByEvent(ctx, e.evID, 10)
	if err != nil || len(orders) != 3 {
		t.Fatalf("GetPaidOrdersByEvent: %d don err=%v", len(orders), err)
	}
	if orders[0].OrderID != fresh || orders[1].OrderID != waiting || orders[2].OrderID != exhausted {
		t.Fatalf("thu tu = [%s %s %s], muon [moi, dang cho, het luot]", orders[0].OrderID, orders[1].OrderID, orders[2].OrderID)
	}
	if orders[1].RefundAttempts != 1 || orders[1].RefundRetryAfter.IsZero() || orders[2].RefundAttempts != domain.MaxAutoRefundAttempts {
		t.Fatalf("thong tin lan thu: %+v / %+v", orders[1], orders[2])
	}

	var idx int
	if err := e.pool.QueryRow(ctx, `SELECT count(*) FROM pg_indexes WHERE indexname = 'idx_orders_event_refundable'`).Scan(&idx); err != nil || idx != 1 {
		t.Fatalf("thieu index idx_orders_event_refundable (count=%d err=%v)", idx, err)
	}
}
