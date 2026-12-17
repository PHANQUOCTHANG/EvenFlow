package app_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/eventflow/eventflow/services/payment/internal/app"
	"github.com/eventflow/eventflow/services/payment/internal/domain"
)

// EV-154: khong khoi tao thanh toan cho don cua su kien da huy, ke ca nhanh PAYMENT_PENDING tra lai
// payment cu; khong tao payment, khong doi trang thai don.
func TestInitiatePayment_SuKienDaHuyThiTuChoi(t *testing.T) {
	for _, st := range []string{"HELD", "PAYMENT_PENDING"} {
		t.Run(st, func(t *testing.T) {
			repo, reg, clock, idGen, logger := setupTestEnvironment()
			repo.orders["ord-c"] = domain.OrderView{
				ID: "ord-c", EventID: "ev-c", IdentityID: "usr-1", Status: st,
				TotalCents: 100000, Currency: "VND", ExpiresAt: clock.Now().Add(10 * time.Minute),
				EventStatus: domain.EventStatusCancelled,
			}
			if st == "PAYMENT_PENDING" {
				repo.payments["pay-old"] = domain.Payment{ID: "pay-old", OrderID: "ord-c", Provider: domain.ProviderSandbox,
					AmountCents: 100000, Currency: "VND", Status: domain.StatusPending}
			}

			_, err := app.NewInitiatePaymentUseCase(repo, reg, clock, idGen, logger).Execute(context.Background(), app.InitiatePaymentInput{
				IdentityID: "usr-1", EventID: "ev-c", OrderID: "ord-c", AmountCents: 100000,
				Currency: "VND", Method: domain.ProviderSandbox, ReturnURL: "/checkout/result",
			})
			if !errors.Is(err, domain.ErrEventCancelled) {
				t.Fatalf("err = %v, muon ErrEventCancelled", err)
			}
			if o := repo.orders["ord-c"]; o.Status != st {
				t.Fatalf("trang thai don doi thanh %s", o.Status)
			}
			if _, err := repo.GetPayment(context.Background(), "pay_test_001"); err == nil {
				t.Fatal("khong duoc tao payment moi")
			}
		})
	}
}

// Chu don khac van 404 truoc (EV-200): khong lo su kien da huy cho nguoi khong phai chu don.
func TestInitiatePayment_SuKienDaHuy_NguoiLaVanLa404(t *testing.T) {
	repo, reg, clock, idGen, logger := setupTestEnvironment()
	repo.orders["ord-c"] = domain.OrderView{ID: "ord-c", EventID: "ev-c", IdentityID: "usr-1", Status: "HELD",
		TotalCents: 100000, ExpiresAt: clock.Now().Add(time.Minute), EventStatus: domain.EventStatusCancelled}
	_, err := app.NewInitiatePaymentUseCase(repo, reg, clock, idGen, logger).Execute(context.Background(), app.InitiatePaymentInput{
		IdentityID: "usr-2", EventID: "ev-c", OrderID: "ord-c", AmountCents: 100000, Method: domain.ProviderSandbox,
	})
	if !errors.Is(err, domain.ErrOrderNotFound) {
		t.Fatalf("err = %v, muon ErrOrderNotFound", err)
	}
}
