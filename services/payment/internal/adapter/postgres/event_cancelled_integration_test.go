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
