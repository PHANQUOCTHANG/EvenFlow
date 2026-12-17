//go:build integration

package postgres_test

// EV-205 - Bo sung kiem thu tich hop cho Repository Postgres (testcontainers): doc don/payment, khoi tao thanh toan,
// webhook SUCCESS/FAILED (BR-O6), payment_inbox, quet don treo, huy don tra kho idempotent (BR-O7), hoan tien (BR-O4).

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/eventflow/eventflow/services/payment/internal/domain"
)

// ---------- helpers ----------

func (e *pgEnv) ticketType(t *testing.T, capacity, available int) string {
	t.Helper()
	id := uuid.NewString()
	ctx := context.Background()
	mustExec(t, e.pool, ctx, `INSERT INTO ticket_types (id, event_id, name, price_cents, quota) VALUES ($1, $2, $3, 1000, 100)`,
		id, e.evID, "tt-"+id)
	mustExec(t, e.pool, ctx, `INSERT INTO ticket_inventory (ticket_type_id, bucket, capacity, available) VALUES ($1, 0, $2, $3)`,
		id, capacity, available)
	return id
}

func (e *pgEnv) hold(t *testing.T, orderID, ttID string, qty int, released bool) {
	t.Helper()
	q := `INSERT INTO seat_holds (order_id, ticket_type_id, bucket, quantity, expires_at) VALUES ($1, $2, 0, $3, now() + interval '5 minutes')`
	if released {
		q = `INSERT INTO seat_holds (order_id, ticket_type_id, bucket, quantity, expires_at, released_at) VALUES ($1, $2, 0, $3, now() + interval '5 minutes', now())`
	}
	mustExec(t, e.pool, context.Background(), q, orderID, ttID, qty)
}

func (e *pgEnv) available(t *testing.T, ttID string) int {
	t.Helper()
	var n int
	if err := e.pool.QueryRow(context.Background(), `SELECT available FROM ticket_inventory WHERE ticket_type_id=$1 AND bucket=0`, ttID).Scan(&n); err != nil {
		t.Fatalf("available: %v", err)
	}
	return n
}

func (e *pgEnv) ticket(t *testing.T, orderID, ttID, status string) {
	t.Helper()
	mustExec(t, e.pool, context.Background(), `INSERT INTO tickets (order_id, ticket_type_id, jti, qr_sig, status) VALUES ($1, $2, $3, 'sig', $4)`,
		orderID, ttID, uuid.NewString(), status)
}

func (e *pgEnv) count(t *testing.T, q string, args ...any) int {
	t.Helper()
	var n int
	if err := e.pool.QueryRow(context.Background(), q, args...).Scan(&n); err != nil {
		t.Fatalf("count %q: %v", q, err)
	}
	return n
}

func (e *pgEnv) age(t *testing.T, orderID string, by string) {
	t.Helper()
	mustExec(t, e.pool, context.Background(),
		`UPDATE orders SET updated_at = now() - $2::interval, created_at = now() - $2::interval WHERE id = $1`, orderID, by)
}

// ---------- GetOrder / GetPayment / GetPaymentByOrder ----------

func TestEV205_PG_GetOrder_FoundAndNotFound(t *testing.T) {
	e := newPGEnv(t)
	oid := e.order(t, "HELD")
	got, err := e.repo.GetOrder(context.Background(), oid)
	if err != nil {
		t.Fatalf("GetOrder: %v", err)
	}
	if got.ID != oid || got.EventID != e.evID || got.Status != "HELD" || got.TotalCents != pgTotal || got.Currency != "VND" {
		t.Errorf("GetOrder = %+v", got)
	}
	if got.ExpiresAt.IsZero() || got.CreatedAt.IsZero() {
		t.Errorf("thieu expires_at/created_at: %+v", got)
	}
	if _, err := e.repo.GetOrder(context.Background(), uuid.NewString()); !errors.Is(err, domain.ErrOrderNotFound) {
		t.Fatalf("don khong ton tai: mong ErrOrderNotFound, nhan %v", err)
	}
	if _, err := e.repo.GetOrder(context.Background(), "not-a-uuid"); err == nil || errors.Is(err, domain.ErrOrderNotFound) {
		t.Fatalf("id sai dinh dang phai tra loi truy van, nhan %v", err)
	}
}

func TestEV205_PG_GetPayment_And_GetPaymentByOrder(t *testing.T) {
	e := newPGEnv(t)
	ctx := context.Background()
	oid := e.order(t, "PAYMENT_PENDING")
	older := uuid.NewString()
	newer := uuid.NewString()
	mustExec(t, e.pool, ctx, `INSERT INTO payments (id, order_id, provider, provider_txn_id, amount_cents, status, raw_payload, created_at)
		VALUES ($1, $2, 'VNPay', 'txn-old', $3, 'FAILED', '{"a":1}', now() - interval '1 hour')`, older, oid, pgTotal)
	mustExec(t, e.pool, ctx, `INSERT INTO payments (id, order_id, provider, provider_txn_id, amount_cents, status, raw_payload, created_at)
		VALUES ($1, $2, 'sandbox', 'txn-new', $3, 'PENDING', '{"k":"v"}', now())`, newer, oid, pgTotal)

	p, err := e.repo.GetPayment(ctx, older)
	if err != nil {
		t.Fatalf("GetPayment: %v", err)
	}
	if p.ID != older || p.OrderID != oid || p.Provider != domain.ProviderVNPay || p.Status != domain.StatusFailed ||
		p.ProviderTxnID != "txn-old" || p.AmountCents != pgTotal || p.RawPayload["a"] != float64(1) {
		t.Errorf("GetPayment = %+v", p)
	}
	if _, err := e.repo.GetPayment(ctx, uuid.NewString()); err == nil {
		t.Error("GetPayment: payment khong ton tai phai tra loi")
	}
	if _, err := e.repo.GetPayment(ctx, "bad"); err == nil {
		t.Error("GetPayment: id sai dinh dang phai tra loi")
	}

	latest, err := e.repo.GetPaymentByOrder(ctx, oid)
	if err != nil {
		t.Fatalf("GetPaymentByOrder: %v", err)
	}
	if latest.ID != newer || latest.Status != domain.StatusPending || latest.RawPayload["k"] != "v" {
		t.Errorf("phai tra payment moi nhat, nhan %+v", latest)
	}
	if _, err := e.repo.GetPaymentByOrder(ctx, uuid.NewString()); err == nil {
		t.Error("GetPaymentByOrder: order khong co payment phai tra loi")
	}
	if _, err := e.repo.GetPaymentByOrder(ctx, "bad"); err == nil {
		t.Error("GetPaymentByOrder: id sai dinh dang phai tra loi")
	}
}

// ---------- CreatePaymentAndMarkPending ----------

func TestEV205_PG_CreatePaymentAndMarkPending_Atomic(t *testing.T) {
	e := newPGEnv(t)
	ctx := context.Background()
	oid := e.order(t, "HELD")
	pay := domain.Payment{
		ID: uuid.NewString(), OrderID: oid, Provider: domain.ProviderSandbox, ProviderTxnID: "txn-create-" + oid,
		AmountCents: pgTotal, Status: domain.StatusPending, RawPayload: map[string]any{"init": true}, CreatedAt: time.Now().UTC(),
	}
	if err := e.repo.CreatePaymentAndMarkPending(ctx, pay); err != nil {
		t.Fatalf("CreatePaymentAndMarkPending: %v", err)
	}
	if got := e.orderStatus(t, oid); got != "PAYMENT_PENDING" {
		t.Errorf("don phai sang PAYMENT_PENDING, nhan %s", got)
	}
	got, err := e.repo.GetPayment(ctx, pay.ID)
	if err != nil || got.Status != domain.StatusPending || got.RawPayload["init"] != true {
		t.Fatalf("payment sau khi tao = %+v err=%v", got, err)
	}

	// Don khong con HELD (vua chuyen PAYMENT_PENDING) => ErrOrderNotHeld, khong chen them payment.
	pay2 := pay
	pay2.ID, pay2.ProviderTxnID = uuid.NewString(), "txn-second-"+oid
	if err := e.repo.CreatePaymentAndMarkPending(ctx, pay2); !errors.Is(err, domain.ErrOrderNotHeld) {
		t.Fatalf("mong ErrOrderNotHeld, nhan %v", err)
	}
	if n := e.count(t, `SELECT count(*) FROM payments WHERE order_id=$1`, oid); n != 1 {
		t.Errorf("khong duoc chen payment thu 2, co %d", n)
	}
}

// Chen payment loi (trung provider+txn) => rollback ca viec doi trang thai don (Quy tac bat bien 1).
func TestEV205_PG_CreatePaymentAndMarkPending_InsertFails_RollsBackOrder(t *testing.T) {
	e := newPGEnv(t)
	other := e.order(t, "PAYMENT_PENDING")
	e.payment(t, other, "txn-dup", "PENDING")
	oid := e.order(t, "HELD")
	pay := domain.Payment{
		ID: uuid.NewString(), OrderID: oid, Provider: domain.ProviderSandbox, ProviderTxnID: "txn-dup",
		AmountCents: pgTotal, Status: domain.StatusPending, CreatedAt: time.Now().UTC(),
	}
	if err := e.repo.CreatePaymentAndMarkPending(context.Background(), pay); err == nil {
		t.Fatal("mong loi khi trung (provider, provider_txn_id)")
	}
	if got := e.orderStatus(t, oid); got != "HELD" {
		t.Errorf("don phai rollback ve HELD, nhan %s", got)
	}
}

// ---------- ProcessPaymentSuccessTx / FailedTx: nhanh con thieu ----------

func TestEV205_PG_SuccessTx_MissingOrder_ErrOrderNotFound(t *testing.T) {
	e := newPGEnv(t)
	_, err := e.repo.ProcessPaymentSuccessTx(context.Background(), pgParams(uuid.NewString(), "txn-ghost", domain.StatusSucceeded, pgTotal))
	if !errors.Is(err, domain.ErrOrderNotFound) {
		t.Fatalf("mong ErrOrderNotFound, nhan %v", err)
	}
}

// BR-O6: webhook SUCCESS lap lai la no-op, khong ghi them outbox order.paid.
func TestEV205_PG_SuccessTx_Replay_ExactlyOnceOutbox(t *testing.T) {
	e := newPGEnv(t)
	oid := e.order(t, "PAYMENT_PENDING")
	txn := "txn-" + oid
	e.payment(t, oid, txn, "PENDING")
	ctx := context.Background()
	first, err := e.repo.ProcessPaymentSuccessTx(ctx, pgParams(oid, txn, domain.StatusSucceeded, pgTotal))
	if err != nil || first.AlreadyDone {
		t.Fatalf("lan 1: %+v %v", first, err)
	}
	second, err := e.repo.ProcessPaymentSuccessTx(ctx, pgParams(oid, txn, domain.StatusSucceeded, pgTotal))
	if err != nil || !second.AlreadyDone || second.OrderID != oid || second.PaymentID != first.PaymentID {
		t.Fatalf("lan 2 phai AlreadyDone cung payment: %+v %v", second, err)
	}
	if n := e.outboxCount(t, oid); n != 1 {
		t.Errorf("mong dung 1 outbox order.paid, co %d", n)
	}
}

// Don HELD (chua PAYMENT_PENDING) van duoc ghi nhan; payment chua ton tai thi duoc chen moi voi id do caller cap.
func TestEV205_PG_SuccessTx_HeldOrder_NoPriorPayment_InsertsWithGivenID(t *testing.T) {
	e := newPGEnv(t)
	oid := e.order(t, "HELD")
	pid := uuid.NewString()
	p := pgParams(oid, "txn-new-"+oid, domain.StatusSucceeded, pgTotal)
	p.PaymentID = pid
	res, err := e.repo.ProcessPaymentSuccessTx(context.Background(), p)
	if err != nil || res.AlreadyDone || res.PaymentID != pid {
		t.Fatalf("res=%+v err=%v", res, err)
	}
	if e.orderStatus(t, oid) != "PAID" || e.paymentStatus(t, oid) != "SUCCEEDED" || e.outboxCount(t, oid) != 1 {
		t.Error("mong PAID/SUCCEEDED/1 outbox")
	}
	// Payload outbox mang so tien cua don (khong phai so tien client gui).
	if n := e.count(t, `SELECT count(*) FROM outbox_events WHERE aggregate_id=$1 AND routing_key='order.paid' AND trace_id='t'
		AND (payload->>'amount_cents')::bigint = $2 AND payload->>'payment_id' = $3`, oid, pgTotal, pid); n != 1 {
		t.Errorf("payload outbox khong khop, khop %d", n)
	}
}

func TestEV205_PG_SuccessTx_ExpiredOrRefundedOrder_ErrOrderNotHeld(t *testing.T) {
	e := newPGEnv(t)
	for _, st := range []string{"EXPIRED", "REFUNDING", "REFUNDED"} {
		oid := e.order(t, st)
		_, err := e.repo.ProcessPaymentSuccessTx(context.Background(), pgParams(oid, "txn-"+oid, domain.StatusSucceeded, pgTotal))
		if !errors.Is(err, domain.ErrOrderNotHeld) {
			t.Errorf("[%s] mong ErrOrderNotHeld, nhan %v", st, err)
		}
		if got := e.orderStatus(t, oid); got != st {
			t.Errorf("[%s] don phai giu nguyen, nhan %s", st, got)
		}
	}
}

// FAILED: callback VNPay mang txn khac txn luu luc khoi tao => khop theo payment_id, cap nhat dung dong, khong chen dong moi.
func TestEV205_PG_FailedTx_MatchesByPaymentID_WhenTxnDiffers(t *testing.T) {
	e := newPGEnv(t)
	oid := e.order(t, "PAYMENT_PENDING")
	pid := e.payment(t, oid, "txn-init-"+oid, "PENDING")
	p := pgParams(oid, "txn-callback-"+oid, domain.StatusFailed, 0)
	p.PaymentID = pid
	res, err := e.repo.ProcessPaymentFailedTx(context.Background(), p)
	if err != nil || res.AlreadyDone || res.PaymentID != pid || res.Status != domain.StatusFailed || res.Success {
		t.Fatalf("res=%+v err=%v", res, err)
	}
	if n := e.count(t, `SELECT count(*) FROM payments WHERE order_id=$1`, oid); n != 1 {
		t.Errorf("khong duoc chen dong moi, co %d dong", n)
	}
	if e.paymentStatus(t, oid) != "FAILED" {
		t.Error("payment phai FAILED")
	}
	if got := e.orderStatus(t, oid); got != "PAYMENT_PENDING" {
		t.Errorf("FAILED khong doi trang thai don, nhan %s", got)
	}
}

// FAILED cho don ton tai nhung chua co payment => chen dong FAILED moi.
func TestEV205_PG_FailedTx_NoPriorPayment_InsertsFailedRow(t *testing.T) {
	e := newPGEnv(t)
	oid := e.order(t, "PAYMENT_PENDING")
	res, err := e.repo.ProcessPaymentFailedTx(context.Background(), pgParams(oid, "txn-first-"+oid, domain.StatusFailed, 123))
	if err != nil || res.AlreadyDone || res.PaymentID == "" {
		t.Fatalf("res=%+v err=%v", res, err)
	}
	if e.paymentStatus(t, oid) != "FAILED" {
		t.Error("payment phai FAILED")
	}
}

// ---------- payment_inbox ----------

func TestEV205_PG_PaymentInbox_SaveIsIdempotent(t *testing.T) {
	e := newPGEnv(t)
	ctx := context.Background()
	mustExec(t, e.pool, ctx, `DELETE FROM payment_inbox`) // DB dung chung giua cac test
	item := domain.PaymentInboxItem{Provider: domain.ProviderSandbox, ProviderTxnID: "inbox-1", Payload: map[string]any{"order_id": "x"}, Attempts: 2}
	id1, err := e.repo.SavePaymentInbox(ctx, item)
	if err != nil || id1 == 0 {
		t.Fatalf("lan 1: id=%d err=%v", id1, err)
	}
	if err := e.repo.IncrementPaymentInboxAttempts(ctx, id1); err != nil {
		t.Fatal(err)
	}
	item.Attempts = 0
	id2, err := e.repo.SavePaymentInbox(ctx, item)
	if err != nil || id2 != id1 {
		t.Fatalf("luu lai cung (provider, txn) phai tra cung id: %d vs %d err=%v", id2, id1, err)
	}
	if n := e.count(t, `SELECT count(*) FROM payment_inbox`); n != 1 {
		t.Errorf("mong 1 dong inbox, co %d", n)
	}
	// ON CONFLICT khong duoc reset attempts da tang.
	if n := e.count(t, `SELECT attempts FROM payment_inbox WHERE id=$1`, id1); n != 3 {
		t.Errorf("attempts = %d, mong 3 (2 ban dau + 1 increment)", n)
	}
	// ReceivedAt zero => dung thoi diem hien tai.
	if n := e.count(t, `SELECT count(*) FROM payment_inbox WHERE id=$1 AND received_at > now() - interval '1 minute'`, id1); n != 1 {
		t.Error("received_at zero phai mac dinh la hien tai")
	}
}

func TestEV205_PG_PaymentInbox_PendingFiltersAndOrder(t *testing.T) {
	e := newPGEnv(t)
	ctx := context.Background()
	mustExec(t, e.pool, ctx, `DELETE FROM payment_inbox`) // DB dung chung giua cac test
	base := time.Now().UTC().Add(-time.Hour)
	save := func(txn string, at time.Time, attempts int) int64 {
		id, err := e.repo.SavePaymentInbox(ctx, domain.PaymentInboxItem{
			Provider: domain.ProviderVNPay, ProviderTxnID: txn, Payload: map[string]any{"txn": txn}, ReceivedAt: at, Attempts: attempts,
		})
		if err != nil {
			t.Fatalf("save %s: %v", txn, err)
		}
		return id
	}
	late := save("late", base.Add(10*time.Minute), 0)
	early := save("early", base, 1)
	done := save("done", base.Add(time.Minute), 0)
	exhausted := save("exhausted", base.Add(2*time.Minute), 10)
	if err := e.repo.MarkPaymentInboxProcessed(ctx, done, time.Time{}); err != nil {
		t.Fatal(err)
	}
	if n := e.count(t, `SELECT count(*) FROM payment_inbox WHERE id=$1 AND processed_at IS NOT NULL`, done); n != 1 {
		t.Fatal("MarkPaymentInboxProcessed phai dat processed_at (zero => now)")
	}

	// Mac dinh maxAttempts=10, limit=50: bo dong da xu ly va dong het so lan thu; cu nhat truoc.
	items, err := e.repo.GetPendingPaymentInbox(ctx, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 || items[0].ID != early || items[1].ID != late {
		t.Fatalf("mong [early late], nhan %+v (exhausted=%d)", items, exhausted)
	}
	if items[0].Provider != domain.ProviderVNPay || items[0].Payload["txn"] != "early" || items[0].Attempts != 1 || items[0].IsProcessed() {
		t.Errorf("dong doc ve sai: %+v", items[0])
	}
	// maxAttempts=1 loai dong da thu 1 lan; limit=1 cat bot.
	items, err = e.repo.GetPendingPaymentInbox(ctx, 5, 1)
	if err != nil || len(items) != 1 || items[0].ID != late {
		t.Fatalf("maxAttempts=1: %+v err=%v", items, err)
	}
	items, err = e.repo.GetPendingPaymentInbox(ctx, 1, 10)
	if err != nil || len(items) != 1 || items[0].ID != early {
		t.Fatalf("limit=1: %+v err=%v", items, err)
	}
	// Explicit processedAt duoc ghi dung.
	ts := time.Now().UTC().Add(-24 * time.Hour).Truncate(time.Second)
	if err := e.repo.MarkPaymentInboxProcessed(ctx, late, ts); err != nil {
		t.Fatal(err)
	}
	if n := e.count(t, `SELECT count(*) FROM payment_inbox WHERE id=$1 AND processed_at=$2`, late, ts); n != 1 {
		t.Error("processed_at phai bang gia tri truyen vao")
	}
}

func TestEV205_PG_PaymentInbox_Stale(t *testing.T) {
	e := newPGEnv(t)
	ctx := context.Background()
	mustExec(t, e.pool, ctx, `DELETE FROM payment_inbox`) // DB dung chung giua cac test
	save := func(txn string, age time.Duration) int64 {
		id, err := e.repo.SavePaymentInbox(ctx, domain.PaymentInboxItem{
			Provider: domain.ProviderMoMo, ProviderTxnID: txn, Payload: map[string]any{}, ReceivedAt: time.Now().UTC().Add(-age),
		})
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	old := save("old", 2*time.Hour)
	older := save("older", 3*time.Hour)
	_ = save("fresh", time.Minute)
	processed := save("processed", 4*time.Hour)
	if err := e.repo.MarkPaymentInboxProcessed(ctx, processed, time.Now()); err != nil {
		t.Fatal(err)
	}

	recs, err := e.repo.GetStalePaymentInbox(ctx, time.Hour, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(recs) != 2 || recs[0].ID != older || recs[1].ID != old {
		t.Fatalf("mong [older old] (cu nhat truoc), nhan %+v", recs)
	}
	if recs[0].Provider != domain.ProviderMoMo || recs[0].Age < 3*time.Hour || recs[1].Age < 2*time.Hour {
		t.Errorf("provider/age sai: %+v", recs)
	}
	recs, err = e.repo.GetStalePaymentInbox(ctx, time.Hour, 1)
	if err != nil || len(recs) != 1 || recs[0].ID != older {
		t.Fatalf("limit=1: %+v err=%v", recs, err)
	}
}

// ---------- GetStalePendingOrders ----------

func TestEV205_PG_GetStalePendingOrders(t *testing.T) {
	e := newPGEnv(t)
	ctx := context.Background()
	withPay := e.order(t, "PAYMENT_PENDING")
	e.payment(t, withPay, "txn-stale-"+withPay, "PENDING")
	e.age(t, withPay, "2 hours")
	noPay := e.order(t, "PAYMENT_PENDING")
	e.age(t, noPay, "3 hours")
	_ = e.order(t, "PAYMENT_PENDING") // moi tao: chua qua nguong
	heldOld := e.order(t, "HELD")
	e.age(t, heldOld, "5 hours")

	got, err := e.repo.GetStalePendingOrders(ctx, time.Hour, 0)
	if err != nil {
		t.Fatal(err)
	}
	// Chi PAYMENT_PENDING qua nguong; updated_at cu nhat truoc.
	if len(got) != 2 || got[0].OrderID != noPay || got[1].OrderID != withPay {
		t.Fatalf("mong [noPay withPay], nhan %+v", got)
	}
	if got[0].PaymentID != "" || got[0].Provider != "" || got[0].ProviderTxnID != "" {
		t.Errorf("don chua co payment phai co truong payment rong: %+v", got[0])
	}
	if got[1].PaymentID == "" || got[1].Provider != domain.ProviderSandbox || got[1].ProviderTxnID != "txn-stale-"+withPay ||
		got[1].Status != "PAYMENT_PENDING" || got[1].TotalCents != pgTotal || got[1].EventID != e.evID {
		t.Errorf("don co payment doc sai: %+v", got[1])
	}
	got, err = e.repo.GetStalePendingOrders(ctx, time.Hour, 1)
	if err != nil || len(got) != 1 || got[0].OrderID != noPay {
		t.Fatalf("limit=1: %+v err=%v", got, err)
	}
}

// ---------- ProcessOrderCancellationTx (BR-O7) ----------

func TestEV205_PG_Cancel_ReleasesHoldsAndInventory_Idempotent(t *testing.T) {
	e := newPGEnv(t)
	ctx := context.Background()
	oid := e.order(t, "PAYMENT_PENDING")
	tt := e.ticketType(t, 10, 5)
	e.hold(t, oid, tt, 3, false)
	e.hold(t, oid, tt, 1, true) // da duoc tra truoc do: khong duoc cong lai kho
	e.payment(t, oid, "txn-cancel-"+oid, "PENDING")

	res, err := e.repo.ProcessOrderCancellationTx(ctx, domain.CancelOrderParams{OrderID: oid, TraceID: "tr-1", Reason: "payment_timeout"})
	if err != nil {
		t.Fatal(err)
	}
	if res.AlreadyDone || res.Status != "CANCELLED" || res.HoldsReleased != 1 || res.TicketsReturned != 3 {
		t.Fatalf("res = %+v", res)
	}
	if got := e.available(t, tt); got != 8 {
		t.Errorf("kho = %d, mong 8 (5 + 3; hold da released khong duoc cong lai)", got)
	}
	if e.orderStatus(t, oid) != "CANCELLED" {
		t.Error("don phai CANCELLED")
	}
	if e.paymentStatus(t, oid) != "FAILED" {
		t.Error("payment PENDING phai thanh FAILED")
	}
	if n := e.count(t, `SELECT count(*) FROM payments WHERE order_id=$1 AND raw_payload->>'cancel_reason'='payment_timeout'`, oid); n != 1 {
		t.Error("raw_payload phai ghi cancel_reason")
	}
	if n := e.count(t, `SELECT count(*) FROM seat_holds WHERE order_id=$1 AND released_at IS NULL`, oid); n != 0 {
		t.Errorf("con %d hold chua released", n)
	}
	if n := e.count(t, `SELECT count(*) FROM outbox_events WHERE aggregate_id=$1 AND routing_key='hold.released' AND trace_id='tr-1'
		AND payload->>'reason'='payment_timeout'`, oid); n != 1 {
		t.Errorf("mong 1 outbox hold.released, co %d", n)
	}

	// Goi lai: idempotent, khong cong kho lan nua, khong them outbox.
	again, err := e.repo.ProcessOrderCancellationTx(ctx, domain.CancelOrderParams{OrderID: oid, Reason: "payment_timeout"})
	if err != nil || !again.AlreadyDone || again.Status != "CANCELLED" {
		t.Fatalf("lan 2 = %+v err=%v", again, err)
	}
	if got := e.available(t, tt); got != 8 {
		t.Errorf("kho sau lan 2 = %d, mong van 8", got)
	}
	if n := e.count(t, `SELECT count(*) FROM outbox_events WHERE aggregate_id=$1 AND routing_key='hold.released'`, oid); n != 1 {
		t.Errorf("khong duoc phat them outbox, co %d", n)
	}
}

func TestEV205_PG_Cancel_NoOpStates(t *testing.T) {
	e := newPGEnv(t)
	ctx := context.Background()
	if _, err := e.repo.ProcessOrderCancellationTx(ctx, domain.CancelOrderParams{OrderID: uuid.NewString()}); !errors.Is(err, domain.ErrOrderNotFound) {
		t.Fatalf("don khong ton tai: mong ErrOrderNotFound, nhan %v", err)
	}
	for _, st := range []string{"CANCELLED", "EXPIRED", "PAID", "ISSUED", "HELD"} {
		oid := e.order(t, st)
		tt := e.ticketType(t, 10, 5)
		if st == "PAID" || st == "ISSUED" || st == "HELD" {
			e.hold(t, oid, tt, 2, false) // khong duoc dong vao hold/kho cua don khong o PAYMENT_PENDING
		}
		res, err := e.repo.ProcessOrderCancellationTx(ctx, domain.CancelOrderParams{OrderID: oid, Reason: "x"})
		if err != nil || !res.AlreadyDone || res.Status != st {
			t.Errorf("[%s] mong AlreadyDone giu status, res=%+v err=%v", st, res, err)
		}
		if got := e.orderStatus(t, oid); got != st {
			t.Errorf("[%s] don bi doi thanh %s", st, got)
		}
		if got := e.available(t, tt); got != 5 {
			t.Errorf("[%s] kho bi dong vao: %d", st, got)
		}
		if n := e.count(t, `SELECT count(*) FROM outbox_events WHERE aggregate_id=$1`, oid); n != 0 {
			t.Errorf("[%s] khong duoc ghi outbox, co %d", st, n)
		}
	}
}

// Don treo khong co hold nao: van huy duoc, tra 0 ve.
func TestEV205_PG_Cancel_NoHolds(t *testing.T) {
	e := newPGEnv(t)
	oid := e.order(t, "PAYMENT_PENDING")
	res, err := e.repo.ProcessOrderCancellationTx(context.Background(), domain.CancelOrderParams{OrderID: oid, Reason: "r"})
	if err != nil || res.AlreadyDone || res.HoldsReleased != 0 || res.TicketsReturned != 0 || res.Status != "CANCELLED" {
		t.Fatalf("res=%+v err=%v", res, err)
	}
}

// ---------- Hoan tien ----------

func TestEV205_PG_GetPaidOrdersByEvent(t *testing.T) {
	e := newPGEnv(t)
	ctx := context.Background()
	paid := e.order(t, "PAID")
	e.payment(t, paid, "txn-paid", "SUCCEEDED")
	issued := e.order(t, "ISSUED")
	e.payment(t, issued, "txn-issued", "SUCCEEDED")
	refunding := e.order(t, "REFUNDING")
	e.payment(t, refunding, "txn-refunding", "SUCCEEDED")
	noPay := e.order(t, "PAID")
	_ = e.order(t, "HELD")
	_ = e.order(t, "CANCELLED")
	_ = e.order(t, "REFUNDED")

	got, err := e.repo.GetPaidOrdersByEvent(ctx, e.evID, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 4 {
		t.Fatalf("mong 4 don PAID/ISSUED/REFUNDING, nhan %d: %+v", len(got), got)
	}
	byID := map[string]domain.RefundOrderInfo{}
	for _, g := range got {
		byID[g.OrderID] = g
	}
	if g := byID[paid]; g.Status != "PAID" || g.Provider != domain.ProviderSandbox || g.ProviderTxnID != "txn-paid" || g.PaymentID == "" ||
		g.TotalCents != pgTotal || g.Currency != "VND" || g.EventID != e.evID {
		t.Errorf("don PAID doc sai: %+v", g)
	}
	if g := byID[noPay]; g.PaymentID != "" || g.Provider != "" {
		t.Errorf("don khong co payment phai co truong payment rong: %+v", g)
	}
	if byID[issued].Status != "ISSUED" || byID[refunding].Status != "REFUNDING" {
		t.Error("thieu don ISSUED/REFUNDING")
	}
	// Don cua su kien khac khong lot vao; limit cat bot.
	if other, err := e.repo.GetPaidOrdersByEvent(ctx, uuid.NewString(), 10); err != nil || len(other) != 0 {
		t.Errorf("su kien khac phai rong: %+v err=%v", other, err)
	}
	if lim, err := e.repo.GetPaidOrdersByEvent(ctx, e.evID, 2); err != nil || len(lim) != 2 {
		t.Errorf("limit=2: %+v err=%v", lim, err)
	}
}

// EV-154: don REFUNDING (da thu, cong loi) xep sau don chua thu du duoc tao truoc, de consumer
// event.cancelled goi theo lo khong bi mot lo day don loi chan mai.
func TestEV154_PG_GetPaidOrdersByEvent_RefundingXepCuoi(t *testing.T) {
	e := newPGEnv(t)
	ctx := context.Background()
	refunding := e.order(t, "REFUNDING")
	e.payment(t, refunding, "txn-refunding-first", "SUCCEEDED")
	paid := e.order(t, "PAID")
	e.payment(t, paid, "txn-paid-later", "SUCCEEDED")

	got, err := e.repo.GetPaidOrdersByEvent(ctx, e.evID, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].OrderID != paid {
		t.Fatalf("lo 1 don phai la don PAID chua thu, nhan %+v", got)
	}
}

// EV-154: lease hoan tien tren Postgres that.
func TestEV154_PG_MarkOrderRefundingTx_Lease(t *testing.T) {
	e := newPGEnv(t)
	ctx := context.Background()
	oid := e.order(t, "PAID")
	e.payment(t, oid, "txn-lease", "SUCCEEDED")
	if _, err := e.repo.MarkOrderRefundingTx(ctx, oid); err != nil {
		t.Fatalf("lan 1: %v", err)
	}
	if _, err := e.repo.MarkOrderRefundingTx(ctx, oid); !errors.Is(err, domain.ErrRefundInProgress) {
		t.Fatalf("lan 2 khi lease con: mong ErrRefundInProgress, nhan %v", err)
	}
	if err := e.repo.ProcessRefundFailedTx(ctx, oid, "", "cong loi"); err != nil {
		t.Fatal(err)
	}
	if _, err := e.repo.MarkOrderRefundingTx(ctx, oid); err != nil {
		t.Fatalf("sau ProcessRefundFailedTx lease phai duoc tha: %v", err)
	}
	if _, err := e.pool.Exec(ctx, `UPDATE orders SET refund_claimed_until = now() - interval '1 second' WHERE id = $1`, oid); err != nil {
		t.Fatal(err)
	}
	if _, err := e.repo.MarkOrderRefundingTx(ctx, oid); err != nil {
		t.Fatalf("lease het han phai gianh lai duoc: %v", err)
	}
}

// markErr goi MarkOrderRefundingTx va chi giu loi (EV-154: ham tra kem ma hoan cua cong).
func markErr(ctx context.Context, e *pgEnv, oid string) error {
	_, err := e.repo.MarkOrderRefundingTx(ctx, oid)
	return err
}

func TestEV205_PG_MarkOrderRefundingTx(t *testing.T) {
	e := newPGEnv(t)
	ctx := context.Background()
	for _, st := range []string{"PAID", "ISSUED"} {
		oid := e.order(t, st)
		if _, err := e.repo.MarkOrderRefundingTx(ctx, oid); err != nil {
			t.Fatalf("[%s] %v", st, err)
		}
		if got := e.orderStatus(t, oid); got != "REFUNDING" {
			t.Errorf("[%s] mong REFUNDING, nhan %s", st, got)
		}
	}
	// REFUNDING khong ai giu lease => gianh duoc (nil), van REFUNDING.
	if oid := e.order(t, "REFUNDING"); markErr(ctx, e, oid) != nil || e.orderStatus(t, oid) != "REFUNDING" {
		t.Errorf("[REFUNDING] mong gianh duoc va giu REFUNDING")
	}
	// EV-154: REFUNDED => ErrAlreadyRefunded (khong nil: ben goi se goi cong hoan tien lan hai), khong doi.
	oid := e.order(t, "REFUNDED")
	if _, err := e.repo.MarkOrderRefundingTx(ctx, oid); !errors.Is(err, domain.ErrAlreadyRefunded) {
		t.Errorf("[REFUNDED] mong ErrAlreadyRefunded, nhan %v", err)
	}
	if got := e.orderStatus(t, oid); got != "REFUNDED" {
		t.Errorf("[REFUNDED] bi doi thanh %s", got)
	}
	for _, st := range []string{"HELD", "PAYMENT_PENDING", "CANCELLED", "EXPIRED"} {
		oid := e.order(t, st)
		if _, err := e.repo.MarkOrderRefundingTx(ctx, oid); !errors.Is(err, domain.ErrOrderNotRefundable) {
			t.Errorf("[%s] mong ErrOrderNotRefundable, nhan %v", st, err)
		}
		if got := e.orderStatus(t, oid); got != st {
			t.Errorf("[%s] bi doi thanh %s", st, got)
		}
	}
	if _, err := e.repo.MarkOrderRefundingTx(ctx, uuid.NewString()); !errors.Is(err, domain.ErrOrderNotFound) {
		t.Errorf("don khong ton tai: mong ErrOrderNotFound, nhan %v", err)
	}
}

func refundParams(orderID, paymentID string) domain.ProcessRefundParams {
	return domain.ProcessRefundParams{
		OrderID: orderID, PaymentID: paymentID, Provider: domain.ProviderSandbox, RefundTxnID: "rf-" + orderID,
		AmountCents: pgTotal, Reason: "event_cancelled", TraceID: "tr-rf",
	}
}

func TestEV205_PG_RefundSuccess_AtomicAndIdempotent(t *testing.T) {
	e := newPGEnv(t)
	ctx := context.Background()
	for _, st := range []string{"PAID", "ISSUED", "REFUNDING"} {
		oid := e.order(t, st)
		pid := e.payment(t, oid, "txn-"+oid, "SUCCEEDED")
		tt := e.ticketType(t, 10, 10)
		e.ticket(t, oid, tt, "ISSUED")
		e.ticket(t, oid, tt, "CHECKED_IN")
		e.ticket(t, oid, tt, "VOID")

		res, err := e.repo.ProcessRefundSuccessTx(ctx, refundParams(oid, pid))
		if err != nil {
			t.Fatalf("[%s] %v", st, err)
		}
		if res.AlreadyDone || res.Status != "REFUNDED" || res.TicketsRefunded != 2 || res.OrderID != oid || res.PaymentID != pid {
			t.Fatalf("[%s] res = %+v", st, res)
		}
		if got := e.orderStatus(t, oid); got != "REFUNDED" {
			t.Errorf("[%s] don = %s", st, got)
		}
		if got := e.paymentStatus(t, oid); got != "REFUNDED" {
			t.Errorf("[%s] payment = %s", st, got)
		}
		if n := e.count(t, `SELECT count(*) FROM payments WHERE order_id=$1 AND raw_payload->>'refund_txn_id'=$2 AND raw_payload->>'refund_reason'='event_cancelled'`,
			oid, "rf-"+oid); n != 1 {
			t.Errorf("[%s] raw_payload thieu thong tin hoan tien", st)
		}
		if n := e.count(t, `SELECT count(*) FROM tickets WHERE order_id=$1 AND status='REFUNDED'`, oid); n != 2 {
			t.Errorf("[%s] mong 2 ve REFUNDED, co %d", st, n)
		}
		if n := e.count(t, `SELECT count(*) FROM tickets WHERE order_id=$1 AND status='VOID'`, oid); n != 1 {
			t.Errorf("[%s] ve VOID khong duoc doi", st)
		}
		if n := e.count(t, `SELECT count(*) FROM outbox_events WHERE aggregate_id=$1 AND routing_key='payment.refunded' AND trace_id='tr-rf'
			AND payload->>'refund_txn_id'=$2`, oid, "rf-"+oid); n != 1 {
			t.Errorf("[%s] mong 1 outbox payment.refunded, co %d", st, n)
		}

		// Goi lai => idempotent, khong phat them outbox.
		again, err := e.repo.ProcessRefundSuccessTx(ctx, refundParams(oid, pid))
		if err != nil || !again.AlreadyDone || again.Status != "REFUNDED" || again.TicketsRefunded != 0 {
			t.Fatalf("[%s] lan 2 = %+v err=%v", st, again, err)
		}
		if n := e.count(t, `SELECT count(*) FROM outbox_events WHERE aggregate_id=$1 AND routing_key='payment.refunded'`, oid); n != 1 {
			t.Errorf("[%s] khong duoc phat them outbox, co %d", st, n)
		}
	}
}

func TestEV205_PG_RefundSuccess_Errors(t *testing.T) {
	e := newPGEnv(t)
	ctx := context.Background()
	if _, err := e.repo.ProcessRefundSuccessTx(ctx, refundParams(uuid.NewString(), "")); !errors.Is(err, domain.ErrOrderNotFound) {
		t.Fatalf("mong ErrOrderNotFound, nhan %v", err)
	}
	for _, st := range []string{"HELD", "PAYMENT_PENDING", "CANCELLED", "EXPIRED"} {
		oid := e.order(t, st)
		if _, err := e.repo.ProcessRefundSuccessTx(ctx, refundParams(oid, "")); !errors.Is(err, domain.ErrOrderNotRefundable) {
			t.Errorf("[%s] mong ErrOrderNotRefundable, nhan %v", st, err)
		}
		if got := e.orderStatus(t, oid); got != st {
			t.Errorf("[%s] bi doi thanh %s", st, got)
		}
		if n := e.count(t, `SELECT count(*) FROM outbox_events WHERE aggregate_id=$1`, oid); n != 0 {
			t.Errorf("[%s] khong duoc ghi outbox", st)
		}
	}
}

func TestEV205_PG_RefundFailed_RecordsErrorOnPayment(t *testing.T) {
	e := newPGEnv(t)
	ctx := context.Background()
	oid := e.order(t, "REFUNDING")
	e.payment(t, oid, "txn-"+oid, "SUCCEEDED")
	if err := e.repo.ProcessRefundFailedTx(ctx, oid, "", "gateway timeout"); err != nil {
		t.Fatal(err)
	}
	if n := e.count(t, `SELECT count(*) FROM payments WHERE order_id=$1 AND raw_payload->>'refund_last_error'='gateway timeout'
		AND raw_payload ? 'refund_attempt_at' AND status='SUCCEEDED'`, oid); n != 1 {
		t.Error("payment phai ghi refund_last_error, giu nguyen status SUCCEEDED")
	}
	if got := e.orderStatus(t, oid); got != "REFUNDING" {
		t.Errorf("don phai giu REFUNDING de retry, nhan %s", got)
	}
	if err := e.repo.ProcessRefundFailedTx(ctx, "bad-uuid", "", "x"); err == nil {
		t.Error("order id sai dinh dang phai tra loi")
	}
}
