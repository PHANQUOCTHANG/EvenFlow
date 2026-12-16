//go:build integration

package postgres_test

import (
	"context"
	"testing"

	"github.com/eventflow/eventflow/services/payment/internal/domain"
)

// DEF-UT-005 (EV-206): webhook thanh cong mang payment_id cua ban ghi PENDING tao luc initiate nhung
// provider_txn_id KHAC (VNPay tra vnp_TransactionNo moi). INSERT trung khoa chinh -> phai roi ve nhanh
// UPDATE ban ghi cu. Truoc khi sua, loi INSERT lam huy ca transaction nen nhanh du phong cung loi va
// webhook bi mat (don khong bao gio sang PAID).
func TestEV206_PG_SuccessTx_ExistingPaymentDifferentTxn_UpdatesInPlace(t *testing.T) {
	e := newPGEnv(t)
	oid := e.order(t, "PAYMENT_PENDING")
	pid := e.payment(t, oid, "init-"+oid, "PENDING")

	p := pgParams(oid, "gw-"+oid, domain.StatusSucceeded, pgTotal)
	p.PaymentID = pid
	res, err := e.repo.ProcessPaymentSuccessTx(context.Background(), p)
	if err != nil {
		t.Fatalf("webhook thanh cong phai duoc ghi nhan, nhan loi: %v", err)
	}
	if res.PaymentID != pid {
		t.Fatalf("phai cap nhat dung ban ghi payment cu %s, nhan %s", pid, res.PaymentID)
	}
	if got := e.orderStatus(t, oid); got != "PAID" {
		t.Fatalf("don phai sang PAID, dang %s", got)
	}
	var n int
	var st, txn string
	if err := e.pool.QueryRow(context.Background(),
		`SELECT count(*), max(status), max(provider_txn_id) FROM payments WHERE order_id=$1`, oid).Scan(&n, &st, &txn); err != nil {
		t.Fatalf("doc payments: %v", err)
	}
	if n != 1 || st != "SUCCEEDED" || txn != "gw-"+oid {
		t.Fatalf("mong 1 payment SUCCEEDED txn gw-..., nhan n=%d status=%s txn=%s", n, st, txn)
	}
	if got := e.outboxCount(t, oid); got != 1 {
		t.Fatalf("mong dung 1 su kien order.paid, nhan %d", got)
	}
}

// DEF-UT-006 (EV-206): loi Postgres xay ra trong luc duyet ket qua (vd event_id khong phai UUID) phai
// tra ve loi, khong duoc coi la "khong co don nao can hoan tien".
func TestEV206_PG_GetPaidOrdersByEvent_SurfacesRowErrors(t *testing.T) {
	e := newPGEnv(t)
	got, err := e.repo.GetPaidOrdersByEvent(context.Background(), "khong-phai-uuid", 10)
	if err == nil {
		t.Fatalf("mong loi tu Postgres, nhan nil va %d don", len(got))
	}
}
