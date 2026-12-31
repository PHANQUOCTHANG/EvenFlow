//go:build integration

package postgres_test

import (
	"context"
	"fmt"
	"sync"
	"testing"

	"github.com/eventflow/eventflow/services/payment/internal/domain"
)

// releaseHold lam dung viec cua sweeper ben ticketing (Repository.ReleaseHold): tra kho hold con mo,
// don HELD -> EXPIRED con don PAYMENT_PENDING giu nguyen. Tra ve so hold thuc su duoc nha.
func (e *pgEnv) releaseHold(orderID string) (int64, error) {
	ctx := context.Background()
	tx, err := e.pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	tag, err := tx.Exec(ctx, `
		WITH claimed AS (
			UPDATE seat_holds SET released_at = now()
			 WHERE order_id = $1 AND released_at IS NULL AND consumed_at IS NULL
			RETURNING ticket_type_id, bucket, quantity
		)
		UPDATE ticket_inventory i SET available = i.available + c.quantity
		  FROM claimed c WHERE i.ticket_type_id = c.ticket_type_id AND i.bucket = c.bucket`, orderID)
	if err != nil {
		return 0, err
	}
	if _, err := tx.Exec(ctx, `UPDATE orders SET status = 'EXPIRED' WHERE id = $1 AND status = 'HELD'`, orderID); err != nil {
		return 0, err
	}
	return tag.RowsAffected(), tx.Commit(ctx)
}

func (e *pgEnv) sweep(t *testing.T, orderID string) int64 {
	t.Helper()
	n, err := e.releaseHold(orderID)
	if err != nil {
		t.Fatalf("nha hold: %v", err)
	}
	return n
}

// pendingOrder tao don PAYMENT_PENDING dang giu qty ve o bucket 0 (kho da tru).
func (e *pgEnv) pendingOrder(t *testing.T, ttID string, qty int) string {
	t.Helper()
	mustExec(t, e.pool, context.Background(),
		`UPDATE ticket_inventory SET available = available - $2 WHERE ticket_type_id = $1 AND bucket = 0`, ttID, qty)
	oid := e.order(t, "PAYMENT_PENDING")
	e.hold(t, oid, ttID, qty, false)
	return oid
}

func (e *pgEnv) pay(t *testing.T, orderID string) domain.WebhookProcessResult {
	t.Helper()
	res, err := e.repo.ProcessPaymentSuccessTx(context.Background(),
		pgParams(orderID, "txn-"+orderID, domain.StatusSucceeded, pgTotal))
	if err != nil {
		t.Fatalf("webhook thanh cong: %v", err)
	}
	return res
}

func (e *pgEnv) openHolds(t *testing.T, orderID, cond string) int {
	t.Helper()
	return e.count(t, `SELECT count(*) FROM seat_holds WHERE order_id = $1 AND `+cond, orderID)
}

// BR-O1: chi co 1 ve. A qua han giu cho, ve ve kho va B mua mat; webhook cua A moi toi. A khong duoc
// PAID (se phat ve thu hai cho mot cho) ma phai sang REFUNDING de hoan tien.
func TestEV151_PG_LatePayment_VeDaBanChoNguoiKhac_HoanTien(t *testing.T) {
	e := newPGEnv(t)
	tt := e.ticketType(t, 1, 1)

	a := e.pendingOrder(t, tt, 1)
	e.sweep(t, a)
	b := e.pendingOrder(t, tt, 1)
	if e.pay(t, b); e.orderStatus(t, b) != "PAID" {
		t.Fatalf("don B = %s, muon PAID", e.orderStatus(t, b))
	}

	res := e.pay(t, a)
	if got := e.orderStatus(t, a); got != "REFUNDING" {
		t.Errorf("OVERSELL: don A = %s, muon REFUNDING", got)
	}
	if !res.RefundRequired || res.AlreadyDone {
		t.Errorf("res = %+v, muon RefundRequired", res)
	}
	if got := e.paymentStatus(t, a); got != "SUCCEEDED" {
		t.Errorf("payment A = %s, muon SUCCEEDED (tien da thu, can hoan)", got)
	}
	if n := e.outboxCount(t, a); n != 0 {
		t.Errorf("khong duoc phat order.paid cho A, co %d", n)
	}
	// Webhook lap lai la no-op.
	if again := e.pay(t, a); !again.AlreadyDone || e.orderStatus(t, a) != "REFUNDING" {
		t.Errorf("webhook lap: %+v, don = %s", again, e.orderStatus(t, a))
	}
}

// Ve da ve kho nhung con hang: giu lai ve cho khach, kho phai tru lai dung mot lan.
func TestEV151_PG_LatePayment_ConVe_GiuLaiVaPaid(t *testing.T) {
	e := newPGEnv(t)
	tt := e.ticketType(t, 5, 5)
	oid := e.pendingOrder(t, tt, 2)
	e.sweep(t, oid)

	res := e.pay(t, oid)
	if res.RefundRequired || e.orderStatus(t, oid) != "PAID" || e.outboxCount(t, oid) != 1 {
		t.Fatalf("res=%+v don=%s outbox=%d", res, e.orderStatus(t, oid), e.outboxCount(t, oid))
	}
	if got := e.available(t, tt); got != 3 {
		t.Errorf("available = %d, muon 3 (2 ve da ban phai duoc tru lai)", got)
	}
	if n := e.openHolds(t, oid, "consumed_at IS NOT NULL AND released_at IS NULL"); n != 1 {
		t.Errorf("hold phai thanh consumed, dem duoc %d", n)
	}
}

// Bucket cu da het nhung bucket khac con: van giu lai duoc, hold tro sang bucket moi.
func TestEV151_PG_LatePayment_LayTuBucketKhac(t *testing.T) {
	e := newPGEnv(t)
	tt := e.ticketType(t, 1, 0)
	mustExec(t, e.pool, context.Background(),
		`INSERT INTO ticket_inventory (ticket_type_id, bucket, capacity, available) VALUES ($1, 7, 3, 3)`, tt)
	oid := e.order(t, "PAYMENT_PENDING")
	e.hold(t, oid, tt, 1, true)

	if e.pay(t, oid); e.orderStatus(t, oid) != "PAID" {
		t.Fatalf("don = %s, muon PAID", e.orderStatus(t, oid))
	}
	if n := e.count(t, `SELECT available FROM ticket_inventory WHERE ticket_type_id = $1 AND bucket = 7`, tt); n != 2 {
		t.Errorf("bucket 7 = %d, muon 2", n)
	}
	if n := e.openHolds(t, oid, "bucket = 7 AND consumed_at IS NOT NULL"); n != 1 {
		t.Errorf("hold chua tro sang bucket 7")
	}
}

// Khe giua PAID va phat ve: het han dung luc do thi sweeper khong duoc nha ve cua don da tra tien.
func TestEV151_PG_PaidDungHan_SweeperKhongNhaVe(t *testing.T) {
	e := newPGEnv(t)
	tt := e.ticketType(t, 1, 1)
	oid := e.pendingOrder(t, tt, 1)
	e.pay(t, oid)

	if n := e.sweep(t, oid); n != 0 {
		t.Errorf("OVERSELL: sweeper nha %d hold cua don PAID", n)
	}
	if got := e.available(t, tt); got != 0 {
		t.Errorf("available = %d, muon 0", got)
	}
}

// Nhieu hold ma chi giu lai duoc mot phan: khong duoc tru kho dang do.
func TestEV151_PG_LatePayment_ThieuMotHangVe_KhongTruDangDo(t *testing.T) {
	e := newPGEnv(t)
	con, het := e.ticketType(t, 5, 5), e.ticketType(t, 1, 0)
	oid := e.order(t, "PAYMENT_PENDING")
	e.hold(t, oid, con, 1, true)
	e.hold(t, oid, het, 1, true)

	if e.pay(t, oid); e.orderStatus(t, oid) != "REFUNDING" {
		t.Fatalf("don = %s, muon REFUNDING", e.orderStatus(t, oid))
	}
	if got := e.available(t, con); got != 5 {
		t.Errorf("kho hang con ve = %d, muon 5", got)
	}
	if n := e.openHolds(t, oid, "released_at IS NOT NULL"); n != 2 {
		t.Errorf("hai hold phai giu trang thai released, co %d", n)
	}
}

// 20 webhook muon dong thoi tranh 5 ve: dung 5 don PAID, 15 don REFUNDING, kho ve 0.
func TestEV151_PG_LatePayment_DongThoi_KhongOversell(t *testing.T) {
	e := newPGEnv(t)
	tt := e.ticketType(t, 5, 5)
	const n = 20
	ids := make([]string, n)
	for i := range ids {
		ids[i] = e.order(t, "PAYMENT_PENDING")
		e.hold(t, ids[i], tt, 1, true)
	}
	runParallel(t, n, func(i int) error {
		_, err := e.repo.ProcessPaymentSuccessTx(context.Background(),
			pgParams(ids[i], "txn-"+ids[i], domain.StatusSucceeded, pgTotal))
		return err
	})
	paid := e.count(t, `SELECT count(*) FROM orders WHERE event_id = $1 AND status = 'PAID'`, e.evID)
	refunding := e.count(t, `SELECT count(*) FROM orders WHERE event_id = $1 AND status = 'REFUNDING'`, e.evID)
	if paid != 5 || refunding != 15 || e.available(t, tt) != 0 {
		t.Fatalf("PAID=%d REFUNDING=%d available=%d, muon 5/15/0", paid, refunding, e.available(t, tt))
	}
}

// Webhook va sweeper chay cung luc tren cung don: ben nao toi truoc thi so ve van khop
// (available + ve da ban = quota).
func TestEV151_PG_WebhookDuaVoiSweeper(t *testing.T) {
	e := newPGEnv(t)
	const n = 30
	tt := e.ticketType(t, n, n)
	ids := make([]string, n)
	for i := range ids {
		ids[i] = e.pendingOrder(t, tt, 1)
	}
	runParallel(t, 2*n, func(i int) error {
		oid := ids[i/2]
		if i%2 == 0 {
			_, err := e.releaseHold(oid)
			return err
		}
		_, err := e.repo.ProcessPaymentSuccessTx(context.Background(),
			pgParams(oid, "txn-"+oid, domain.StatusSucceeded, pgTotal))
		return err
	})
	paid := e.count(t, `SELECT count(*) FROM orders WHERE event_id = $1 AND status = 'PAID'`, e.evID)
	if got := e.available(t, tt); paid != n || got != 0 {
		t.Fatalf("PAID=%d available=%d, muon %d/0 (tong phai bang quota)", paid, got, n)
	}
}

func runParallel(t *testing.T, n int, fn func(i int) error) {
	t.Helper()
	start := make(chan struct{})
	errs := make(chan error, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			if err := fn(i); err != nil {
				errs <- fmt.Errorf("lan %d: %w", i, err)
			}
		}()
	}
	close(start)
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
}

// Sweeper chi nhan don REFUNDING cua su kien chua huy, da thu tien va khong ai dang giu lease.
func TestEV151_PG_ListUnfulfillableOrders(t *testing.T) {
	e := newPGEnv(t)
	ctx := context.Background()
	seed := func(status string) string {
		oid := e.order(t, status)
		e.payment(t, oid, "txn-"+oid, "SUCCEEDED")
		return oid
	}
	want := seed("REFUNDING")
	seed("PAID")
	seed("ISSUED")
	leased := seed("REFUNDING")
	if err := e.repo.MarkOrderRefundingTx(ctx, leased); err != nil {
		t.Fatal(err)
	}
	cancelled := newPGEnv(t)
	cancelled.payment(t, cancelled.order(t, "REFUNDING"), "txn-"+cancelled.evID, "SUCCEEDED")
	cancelled.cancelEvent(t, "1 hour")

	got, err := e.repo.ListUnfulfillableOrders(ctx, 1000)
	if err != nil {
		t.Fatal(err)
	}
	var mine []domain.RefundOrderInfo
	for _, o := range got {
		if o.EventID == cancelled.evID {
			t.Errorf("khong duoc lay don cua su kien da huy")
		}
		if o.EventID == e.evID {
			mine = append(mine, o)
		}
	}
	if len(mine) != 1 || mine[0].OrderID != want || mine[0].TotalCents != pgTotal ||
		mine[0].PaymentID == "" || mine[0].Provider != domain.ProviderSandbox || mine[0].ProviderTxnID != "txn-"+want {
		t.Fatalf("danh sach = %+v, muon dung don %s", mine, want)
	}
}
