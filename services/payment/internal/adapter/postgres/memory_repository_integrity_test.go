package postgres_test

// EV-200 plan review 2a: MemoryRepository.ProcessPaymentFailedTx tra domain.ErrOrderNotFound cho don khong
// ton tai (tuong duong Postgres), va khong ghi de payment SUCCEEDED / don PAID,ISSUED (AlreadyDone).

import (
	"context"
	"errors"
	"testing"

	"github.com/eventflow/eventflow/services/payment/internal/adapter/postgres"
	"github.com/eventflow/eventflow/services/payment/internal/domain"
)

func TestEV200_Memory_FailedTx_MissingOrder_ErrOrderNotFound(t *testing.T) {
	repo := postgres.NewMemoryRepository()
	_, err := repo.ProcessPaymentFailedTx(context.Background(), domain.ProcessWebhookParams{
		Provider: domain.ProviderSandbox, ProviderTxnID: "t1", OrderID: "ghost", Status: domain.StatusFailed,
	})
	if !errors.Is(err, domain.ErrOrderNotFound) {
		t.Fatalf("mong ErrOrderNotFound, nhan %v", err)
	}
}

func TestEV200_Memory_FailedTx_DoesNotOverwriteSucceeded(t *testing.T) {
	for _, orderStatus := range []string{"PAID", "ISSUED"} {
		orderStatus := orderStatus
		t.Run(orderStatus, func(t *testing.T) {
			repo := postgres.NewMemoryRepository()
			repo.SeedOrder(domain.OrderView{ID: "o1", EventID: "e", IdentityID: "u", Status: orderStatus, TotalCents: 100, Currency: "VND"})
			repo.SeedPayment(domain.Payment{ID: "p1", OrderID: "o1", Provider: domain.ProviderSandbox, ProviderTxnID: "t1",
				AmountCents: 100, Status: domain.StatusSucceeded})
			res, err := repo.ProcessPaymentFailedTx(context.Background(), domain.ProcessWebhookParams{
				Provider: domain.ProviderSandbox, ProviderTxnID: "t1", OrderID: "o1", Status: domain.StatusFailed,
			})
			if err != nil || !res.AlreadyDone {
				t.Fatalf("mong AlreadyDone khong loi, res=%+v err=%v", res, err)
			}
			p, _ := repo.GetPayment(context.Background(), "p1")
			if p.Status != domain.StatusSucceeded {
				t.Errorf("payment phai giu SUCCEEDED, nhan %s", p.Status)
			}
		})
	}
}
