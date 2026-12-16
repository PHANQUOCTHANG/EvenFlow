//go:build integration

package postgres_test

// EV-200 - Repository Postgres that (testcontainers): AC-1/3 (so tien), AC-4/4b (FAILED sau SUCCEEDED, trang thai
// don), plan review (FAILED cho don chua ton tai => ErrOrderNotFound; ON CONFLICT khong ghi de SUCCEEDED; dong thoi
// SUCCESS||FAILED khong deadlock). Chay: TESTCONTAINERS_RYUK_DISABLED=true go test -tags integration -race ./internal/adapter/postgres

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/eventflow/eventflow/libs/go/testx"
	"github.com/eventflow/eventflow/services/payment/internal/adapter/postgres"
	"github.com/eventflow/eventflow/services/payment/internal/domain"
)

const pgTotal int64 = 50_000_000

type pgEnv struct {
	pool *pgxpool.Pool
	repo *postgres.Repository
	evID string
	uid  string
}

func newPGEnv(t *testing.T) *pgEnv {
	t.Helper()
	pool, err := pgxpool.New(context.Background(), testx.Postgres(t))
	if err != nil {
		t.Fatalf("connect postgres: %v", err)
	}
	t.Cleanup(pool.Close)
	e := &pgEnv{pool: pool, repo: postgres.NewRepository(pool), evID: uuid.NewString(), uid: uuid.NewString()}
	ctx := context.Background()
	mustExec(t, pool, ctx, `INSERT INTO identities (id, email, password_hash) VALUES ($1, $2, 'x')`, e.uid, e.uid+"@t.local")
	mustExec(t, pool, ctx, `INSERT INTO events (id, organizer_id, slug, title, starts_at, sale_start_at)
		VALUES ($1, $2, $3, 'ev', now() + interval '30 days', now())`, e.evID, e.uid, "ev-"+e.evID)
	return e
}

func mustExec(t *testing.T, pool *pgxpool.Pool, ctx context.Context, q string, args ...any) {
	t.Helper()
	if _, err := pool.Exec(ctx, q, args...); err != nil {
		t.Fatalf("exec %q: %v", q, err)
	}
}

// order tao don moi (moi don can identity rieng vi uq_active_order_per_identity_event).
func (e *pgEnv) order(t *testing.T, status string) string {
	t.Helper()
	id, uid := uuid.NewString(), uuid.NewString()
	ctx := context.Background()
	mustExec(t, e.pool, ctx, `INSERT INTO identities (id, email, password_hash) VALUES ($1, $2, 'x')`, uid, uid+"@t.local")
	mustExec(t, e.pool, ctx, `INSERT INTO orders (id, event_id, identity_id, status, total_cents, expires_at)
		VALUES ($1, $2, $3, $4, $5, now() + interval '10 minutes')`, id, e.evID, uid, status, pgTotal)
	return id
}

func (e *pgEnv) payment(t *testing.T, orderID, txn, status string) string {
	t.Helper()
	id := uuid.NewString()
	mustExec(t, e.pool, context.Background(), `INSERT INTO payments (id, order_id, provider, provider_txn_id, amount_cents, status)
		VALUES ($1, $2, 'sandbox', $3, $4, $5)`, id, orderID, txn, pgTotal, status)
	return id
}

func (e *pgEnv) orderStatus(t *testing.T, id string) string {
	t.Helper()
	var s string
	if err := e.pool.QueryRow(context.Background(), `SELECT status FROM orders WHERE id=$1`, id).Scan(&s); err != nil {
		t.Fatalf("order status: %v", err)
	}
	return s
}

func (e *pgEnv) paymentStatus(t *testing.T, orderID string) string {
	t.Helper()
	var s string
	if err := e.pool.QueryRow(context.Background(), `SELECT status FROM payments WHERE order_id=$1 ORDER BY created_at DESC LIMIT 1`, orderID).Scan(&s); err != nil {
		t.Fatalf("payment status: %v", err)
	}
	return s
}

func (e *pgEnv) outboxCount(t *testing.T, orderID string) int {
	t.Helper()
	var n int
	if err := e.pool.QueryRow(context.Background(),
		`SELECT count(*) FROM outbox_events WHERE aggregate_id=$1 AND routing_key='order.paid'`, orderID).Scan(&n); err != nil {
		t.Fatalf("outbox: %v", err)
	}
	return n
}

func pgParams(orderID, txn string, status domain.PaymentStatus, amount int64) domain.ProcessWebhookParams {
	return domain.ProcessWebhookParams{
		Provider: domain.ProviderSandbox, ProviderTxnID: txn, OrderID: orderID, AmountCents: amount,
		Currency: "VND", Status: status, RawPayload: map[string]any{"k": "v"}, TraceID: "t",
	}
}

func TestEV200_AC1_PG_SuccessTx_WrongAmount_Rejected(t *testing.T) {
	e := newPGEnv(t)
	for _, st := range []string{"HELD", "PAYMENT_PENDING"} {
		oid := e.order(t, st)
		txn := "txn-" + oid
		e.payment(t, oid, txn, "PENDING")
		_, err := e.repo.ProcessPaymentSuccessTx(context.Background(), pgParams(oid, txn, domain.StatusSucceeded, 1))
		if !errors.Is(err, domain.ErrAmountMismatch) {
			t.Fatalf("AC-1 [%s]: mong ErrAmountMismatch, nhan %v", st, err)
		}
		if got := e.orderStatus(t, oid); got != st {
			t.Errorf("AC-1 [%s]: don phai giu nguyen, nhan %s", st, got)
		}
		if got := e.paymentStatus(t, oid); got == "SUCCEEDED" {
			t.Errorf("AC-1 [%s]: payment khong duoc SUCCEEDED", st)
		}
		if n := e.outboxCount(t, oid); n != 0 {
			t.Errorf("AC-1 [%s]: khong duoc ghi outbox order.paid, co %d", st, n)
		}
	}
}

func TestEV200_AC3_PG_SuccessTx_MissingAmount_Rejected(t *testing.T) {
	e := newPGEnv(t)
	oid := e.order(t, "PAYMENT_PENDING")
	_, err := e.repo.ProcessPaymentSuccessTx(context.Background(), pgParams(oid, "txn-"+oid, domain.StatusSucceeded, 0))
	if !errors.Is(err, domain.ErrAmountMismatch) {
		t.Fatalf("AC-3: mong ErrAmountMismatch khi amount=0, nhan %v", err)
	}
	if got := e.orderStatus(t, oid); got != "PAYMENT_PENDING" {
		t.Errorf("AC-3: don phai giu PAYMENT_PENDING, nhan %s", got)
	}
}

// AC-2 regression guard.
func TestEV200_AC2_PG_SuccessTx_CorrectAmount_Paid(t *testing.T) {
	e := newPGEnv(t)
	oid := e.order(t, "PAYMENT_PENDING")
	txn := "txn-" + oid
	e.payment(t, oid, txn, "PENDING")
	res, err := e.repo.ProcessPaymentSuccessTx(context.Background(), pgParams(oid, txn, domain.StatusSucceeded, pgTotal))
	if err != nil || res.AlreadyDone {
		t.Fatalf("AC-2: res=%+v err=%v", res, err)
	}
	if e.orderStatus(t, oid) != "PAID" || e.paymentStatus(t, oid) != "SUCCEEDED" || e.outboxCount(t, oid) != 1 {
		t.Errorf("AC-2: mong PAID/SUCCEEDED/1 outbox")
	}
}

func TestEV200_AC4b_PG_SuccessTx_PaidOrIssued_WrongAmount_AlreadyDone(t *testing.T) {
	e := newPGEnv(t)
	for _, st := range []string{"PAID", "ISSUED"} {
		oid := e.order(t, st)
		res, err := e.repo.ProcessPaymentSuccessTx(context.Background(), pgParams(oid, "txn-"+oid, domain.StatusSucceeded, 1))
		if err != nil || !res.AlreadyDone {
			t.Errorf("AC-4b [%s]: mong AlreadyDone khong loi, res=%+v err=%v", st, res, err)
		}
		if e.orderStatus(t, oid) != st {
			t.Errorf("AC-4b [%s]: don phai giu nguyen", st)
		}
	}
}

func TestEV200_AC4b_PG_SuccessTx_CancelledOrder_ErrOrderNotHeld(t *testing.T) {
	e := newPGEnv(t)
	oid := e.order(t, "CANCELLED")
	_, err := e.repo.ProcessPaymentSuccessTx(context.Background(), pgParams(oid, "txn-"+oid, domain.StatusSucceeded, pgTotal))
	if !errors.Is(err, domain.ErrOrderNotHeld) {
		t.Fatalf("AC-4b: mong ErrOrderNotHeld, nhan %v", err)
	}
}

// Plan review 2b (regression guard): dong payment FAILED cung txn, don PAYMENT_PENDING, dung tien => PAID/SUCCEEDED.
func TestEV200_PlanReview2b_PG_SuccessTx_AfterFailedRow_Paid(t *testing.T) {
	e := newPGEnv(t)
	oid := e.order(t, "PAYMENT_PENDING")
	txn := "txn-" + oid
	e.payment(t, oid, txn, "FAILED")
	if _, err := e.repo.ProcessPaymentSuccessTx(context.Background(), pgParams(oid, txn, domain.StatusSucceeded, pgTotal)); err != nil {
		t.Fatalf("mong thanh cong, nhan %v", err)
	}
	if e.orderStatus(t, oid) != "PAID" || e.paymentStatus(t, oid) != "SUCCEEDED" {
		t.Errorf("mong PAID/SUCCEEDED")
	}
}

// AC-4: payment SUCCEEDED (don PAID) -> FAILED cung giao dich => AlreadyDone, payment giu SUCCEEDED.
func TestEV200_AC4_PG_FailedTx_AfterSucceeded_AlreadyDone(t *testing.T) {
	e := newPGEnv(t)
	oid := e.order(t, "PAYMENT_PENDING")
	txn := "txn-" + oid
	e.payment(t, oid, txn, "PENDING")
	if _, err := e.repo.ProcessPaymentSuccessTx(context.Background(), pgParams(oid, txn, domain.StatusSucceeded, pgTotal)); err != nil {
		t.Fatalf("buoc SUCCESS: %v", err)
	}
	res, err := e.repo.ProcessPaymentFailedTx(context.Background(), pgParams(oid, txn, domain.StatusFailed, 0))
	if err != nil {
		t.Fatalf("AC-4: khong mong loi, nhan %v", err)
	}
	if !res.AlreadyDone {
		t.Errorf("AC-4: mong AlreadyDone=true, nhan %+v", res)
	}
	if got := e.paymentStatus(t, oid); got != "SUCCEEDED" {
		t.Errorf("AC-4: payment phai giu SUCCEEDED, nhan %s", got)
	}
	if got := e.orderStatus(t, oid); got != "PAID" {
		t.Errorf("AC-4: don phai giu PAID, nhan %s", got)
	}
}

// AC-4 / plan review 2: don PAID/ISSUED (txn khac, hoac payment SUCCEEDED) -> FAILED => AlreadyDone, dong SUCCEEDED khong doi.
func TestEV200_AC4_PG_FailedTx_OnPaidOrIssuedOrder_AlreadyDone(t *testing.T) {
	e := newPGEnv(t)
	for _, st := range []string{"PAID", "ISSUED"} {
		oid := e.order(t, st)
		e.payment(t, oid, "txn-orig-"+oid, "SUCCEEDED")
		res, err := e.repo.ProcessPaymentFailedTx(context.Background(), pgParams(oid, "txn-other-"+oid, domain.StatusFailed, 0))
		if err != nil || !res.AlreadyDone {
			t.Errorf("AC-4 [%s]: mong AlreadyDone khong loi, res=%+v err=%v", st, res, err)
		}
		var n int
		_ = e.pool.QueryRow(context.Background(), `SELECT count(*) FROM payments WHERE order_id=$1`, oid).Scan(&n)
		if n != 1 || e.paymentStatus(t, oid) != "SUCCEEDED" {
			t.Errorf("AC-4 [%s]: khong duoc chen/ghi de payment (rows=%d status=%s)", st, n, e.paymentStatus(t, oid))
		}
	}
}

// AC-5 regression guard.
func TestEV200_AC5_PG_FailedTx_PendingPayment_MarkedFailed(t *testing.T) {
	e := newPGEnv(t)
	oid := e.order(t, "PAYMENT_PENDING")
	txn := "txn-" + oid
	e.payment(t, oid, txn, "PENDING")
	res, err := e.repo.ProcessPaymentFailedTx(context.Background(), pgParams(oid, txn, domain.StatusFailed, 0))
	if err != nil || res.AlreadyDone {
		t.Fatalf("AC-5: res=%+v err=%v", res, err)
	}
	if got := e.paymentStatus(t, oid); got != "FAILED" {
		t.Errorf("AC-5: mong FAILED, nhan %s", got)
	}
}

// AC-4b / plan review 2a: don khong ton tai => ErrOrderNotFound (de use case luu payment_inbox), khong phai loi FK/commit.
func TestEV200_AC4b_PG_FailedTx_MissingOrder_ErrOrderNotFound(t *testing.T) {
	e := newPGEnv(t)
	_, err := e.repo.ProcessPaymentFailedTx(context.Background(), pgParams(uuid.NewString(), "txn-ghost", domain.StatusFailed, 0))
	if !errors.Is(err, domain.ErrOrderNotFound) {
		t.Fatalf("mong ErrOrderNotFound, nhan %v", err)
	}
}

// Plan review: ON CONFLICT upsert khong bao gio ghi de dong SUCCEEDED (kiem tra truc tiep dong, ke ca khi order_id khac).
func TestEV200_PG_FailedTx_UpsertNeverOverwritesSucceededRow(t *testing.T) {
	e := newPGEnv(t)
	oid := e.order(t, "PAYMENT_PENDING") // don chua PAID nhung payment da SUCCEEDED (hang bat thuong)
	txn := "txn-" + oid
	e.payment(t, oid, txn, "SUCCEEDED")
	if _, err := e.repo.ProcessPaymentFailedTx(context.Background(), pgParams(oid, txn, domain.StatusFailed, 0)); err != nil {
		t.Fatalf("khong mong loi, nhan %v", err)
	}
	if got := e.paymentStatus(t, oid); got != "SUCCEEDED" {
		t.Errorf("payment SUCCEEDED bi ghi de thanh %s", got)
	}
}

// Plan review 3: SUCCESS va FAILED song song cung provider_txn_id (~20 vong, chay voi -race): khong deadlock/timeout,
// ket qua cuoi PAID/SUCCEEDED.
func TestEV200_PG_Concurrent_SuccessAndFailed_NoDeadlock_FinalPaid(t *testing.T) {
	e := newPGEnv(t)
	for i := 0; i < 20; i++ {
		oid := e.order(t, "PAYMENT_PENDING")
		txn := fmt.Sprintf("txn-conc-%s", oid)
		e.payment(t, oid, txn, "PENDING")

		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		var wg sync.WaitGroup
		errs := make([]error, 2)
		start := make(chan struct{})
		wg.Add(2)
		go func() {
			defer wg.Done()
			<-start
			_, errs[0] = e.repo.ProcessPaymentSuccessTx(ctx, pgParams(oid, txn, domain.StatusSucceeded, pgTotal))
		}()
		go func() {
			defer wg.Done()
			<-start
			// Lech pha 0..5ms de phu ca hai thu tu den (FAILED truoc / sau SUCCESS).
			time.Sleep(time.Duration(i%6) * time.Millisecond)
			_, errs[1] = e.repo.ProcessPaymentFailedTx(ctx, pgParams(oid, txn, domain.StatusFailed, 0))
		}()
		close(start)
		wg.Wait()
		timedOut := ctx.Err() != nil
		cancel()
		if timedOut {
			t.Fatalf("vong %d: qua han 15s - nghi deadlock", i)
		}
		for j, err := range errs {
			if err != nil {
				t.Fatalf("vong %d: goroutine %d loi: %v", i, j, err)
			}
		}
		if e.orderStatus(t, oid) != "PAID" || e.paymentStatus(t, oid) != "SUCCEEDED" {
			t.Fatalf("vong %d: ket qua cuoi phai PAID/SUCCEEDED, nhan %s/%s", i, e.orderStatus(t, oid), e.paymentStatus(t, oid))
		}
		if n := e.outboxCount(t, oid); n != 1 {
			t.Fatalf("vong %d: mong dung 1 outbox order.paid, co %d", i, n)
		}
	}
}
