//go:build integration

package postgres_test

import (
	"context"
	"testing"

	"github.com/eventflow/eventflow/services/payment/internal/domain"
)

// Review EV-200 F2: FAILED mang payment_id cua dong PENDING nhung ma giao dich khac (VNPay vnp_TransactionNo)
// phai danh FAILED dung dong do, khong tra loi khoa chinh / 500 va khong tao dong moi.
func TestEV200_R1_PG_FailedByPaymentID_DifferentTxn_MarksPendingFailed(t *testing.T) {
	e := newPGEnv(t)
	o := e.order(t, "PAYMENT_PENDING")
	pid := e.payment(t, o, "vnp_init_txn", "PENDING")
	p := pgParams(o, "bank-txn-999", domain.StatusFailed, pgTotal)
	p.PaymentID = pid
	if _, err := e.repo.ProcessPaymentFailedTx(context.Background(), p); err != nil {
		t.Fatalf("khong duoc loi: %v", err)
	}
	var n int
	var st string
	if err := e.pool.QueryRow(context.Background(), `SELECT count(*), max(status) FROM payments WHERE order_id=$1`, o).Scan(&n, &st); err != nil {
		t.Fatal(err)
	}
	if n != 1 || st != "FAILED" {
		t.Errorf("mong dung 1 dong FAILED, nhan %d dong, status %s", n, st)
	}
}

// Review F2 + AC-4: dong SUCCEEDED tim thay qua payment_id cung khong bao gio bi ghi de.
func TestEV200_R1_PG_FailedByPaymentID_SucceededRow_AlreadyDone(t *testing.T) {
	e := newPGEnv(t)
	o := e.order(t, "PAYMENT_PENDING")
	pid := e.payment(t, o, "vnp_init_txn2", "SUCCEEDED")
	p := pgParams(o, "bank-txn-1000", domain.StatusFailed, pgTotal)
	p.PaymentID = pid
	res, err := e.repo.ProcessPaymentFailedTx(context.Background(), p)
	if err != nil || !res.AlreadyDone {
		t.Fatalf("mong AlreadyDone, nhan res=%+v err=%v", res, err)
	}
	if s := e.paymentStatus(t, o); s != "SUCCEEDED" {
		t.Errorf("payment phai giu SUCCEEDED, nhan %s", s)
	}
}
