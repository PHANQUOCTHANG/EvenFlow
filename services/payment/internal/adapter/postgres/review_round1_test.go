package postgres_test

import (
	"context"
	"testing"
	"time"

	"github.com/eventflow/eventflow/services/payment/internal/adapter/postgres"
	"github.com/eventflow/eventflow/services/payment/internal/domain"
)

func r1Seed(r *postgres.MemoryRepository) {
	r.SeedOrder(domain.OrderView{ID: "o1", EventID: "e", IdentityID: "u", Status: "PAYMENT_PENDING", TotalCents: 100,
		Currency: "VND", ExpiresAt: time.Now().Add(time.Hour)})
	r.SeedPayment(domain.Payment{ID: "p1", OrderID: "o1", Provider: domain.ProviderSandbox, ProviderTxnID: "txnX",
		AmountCents: 100, Status: domain.StatusPending})
}

// Challenge muc 3: FAILED cua mot giao dich KHAC tren cung don khong duoc lat thanh toan dang cho (giong Postgres).
func TestEV200_R1_Memory_FailedOtherTxn_DoesNotTouchPendingPayment(t *testing.T) {
	r := postgres.NewMemoryRepository()
	r1Seed(r)
	ctx := context.Background()
	if _, err := r.ProcessPaymentFailedTx(ctx, domain.ProcessWebhookParams{Provider: domain.ProviderSandbox, ProviderTxnID: "txnY", OrderID: "o1"}); err != nil {
		t.Fatal(err)
	}
	if p, _ := r.GetPayment(ctx, "p1"); p.Status != domain.StatusPending {
		t.Errorf("p1 (txnX) phai giu PENDING, nhan %s", p.Status)
	}
}

// Review F2: callback VNPay mang ma giao dich khac ma luu luc khoi tao nhung co payment_id -> danh FAILED dung dong.
func TestEV200_R1_Memory_FailedByPaymentID_DifferentTxn_MarksFailed(t *testing.T) {
	r := postgres.NewMemoryRepository()
	r1Seed(r)
	ctx := context.Background()
	if _, err := r.ProcessPaymentFailedTx(ctx, domain.ProcessWebhookParams{Provider: domain.ProviderSandbox, ProviderTxnID: "bank-123", PaymentID: "p1", OrderID: "o1"}); err != nil {
		t.Fatal(err)
	}
	if p, _ := r.GetPayment(ctx, "p1"); p.Status != domain.StatusFailed {
		t.Errorf("p1 phai FAILED, nhan %s", p.Status)
	}
}
