package app_test

// EV-200 AC-6 (tang app): chi chu don moi duoc tao thanh toan.
//
// Gia dinh giao dien (implementer phai tuan theo):
//   - app.InitiatePaymentInput co them truong `IdentityID string` (UUID cua nguoi goi, do handler doc tu
//     header gateway qua libs/go/authx).
//   - Neu order.IdentityID != in.IdentityID => tra domain.ErrOrderNotFound (handler map sang 404, khong lo
//     don ton tai), TRUOC moi kiem tra khac (event/trang thai/so tien), va khong tao payment.
//   - Ap dung ca khi don dang PAYMENT_PENDING (nhanh tra lai payment cu).

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/eventflow/eventflow/services/payment/internal/app"
	"github.com/eventflow/eventflow/services/payment/internal/domain"
)

func ownershipInput(identity string) app.InitiatePaymentInput {
	return app.InitiatePaymentInput{
		EventID: "ev-rock", OrderID: "ord-own", HoldID: "hld-1", AmountCents: 250000, Currency: "VND",
		Method: domain.ProviderSandbox, BuyerName: "B", BuyerEmail: "b@example.com",
		ReturnURL: "/checkout/result", IdentityID: identity,
	}
}

func TestEV200_AC6_InitiatePayment_NonOwnerHeldOrder_NotFound(t *testing.T) {
	repo, reg, clock, idGen, logger := setupTestEnvironment()
	repo.orders["ord-own"] = domain.OrderView{
		ID: "ord-own", EventID: "ev-rock", IdentityID: "usr-A", Status: "HELD", TotalCents: 250000,
		Currency: "VND", ExpiresAt: clock.Now().Add(10 * time.Minute),
	}
	uc := app.NewInitiatePaymentUseCase(repo, reg, clock, idGen, logger)

	_, err := uc.Execute(context.Background(), ownershipInput("usr-B"))
	if !errors.Is(err, domain.ErrOrderNotFound) {
		t.Fatalf("AC-6: mong ErrOrderNotFound cho nguoi khong phai chu don, nhan %v", err)
	}
	if len(repo.payments) != 0 {
		t.Errorf("AC-6: khong duoc tao payment, co %d", len(repo.payments))
	}
	if repo.orders["ord-own"].Status != "HELD" {
		t.Errorf("AC-6: don phai giu HELD, nhan %s", repo.orders["ord-own"].Status)
	}
}

func TestEV200_AC6_InitiatePayment_NonOwnerPaymentPendingOrder_NotFound(t *testing.T) {
	repo, reg, clock, idGen, logger := setupTestEnvironment()
	repo.orders["ord-own"] = domain.OrderView{
		ID: "ord-own", EventID: "ev-rock", IdentityID: "usr-A", Status: "PAYMENT_PENDING", TotalCents: 250000,
		Currency: "VND", ExpiresAt: clock.Now().Add(10 * time.Minute),
	}
	repo.payments["pay-existing"] = domain.Payment{
		ID: "pay-existing", OrderID: "ord-own", Provider: domain.ProviderSandbox, ProviderTxnID: "sbx_txn_x",
		AmountCents: 250000, Currency: "VND", Status: domain.StatusPending,
	}
	uc := app.NewInitiatePaymentUseCase(repo, reg, clock, idGen, logger)

	out, err := uc.Execute(context.Background(), ownershipInput("usr-B"))
	if !errors.Is(err, domain.ErrOrderNotFound) {
		t.Fatalf("AC-6: mong ErrOrderNotFound (khong tra lai payment cua nguoi khac), nhan out=%+v err=%v", out, err)
	}
	if out.PaymentID != "" || out.RedirectURL != "" {
		t.Errorf("AC-6: khong duoc lo payment/redirect cua don nguoi khac: %+v", out)
	}
}

// Regression guard: chu don van tao duoc thanh toan.
func TestEV200_AC6_InitiatePayment_Owner_Succeeds(t *testing.T) {
	repo, reg, clock, idGen, logger := setupTestEnvironment()
	repo.orders["ord-own"] = domain.OrderView{
		ID: "ord-own", EventID: "ev-rock", IdentityID: "usr-A", Status: "HELD", TotalCents: 250000,
		Currency: "VND", ExpiresAt: clock.Now().Add(10 * time.Minute),
	}
	uc := app.NewInitiatePaymentUseCase(repo, reg, clock, idGen, logger)

	out, err := uc.Execute(context.Background(), ownershipInput("usr-A"))
	if err != nil {
		t.Fatalf("AC-6: chu don phai thanh cong, nhan %v", err)
	}
	if out.PaymentID == "" {
		t.Errorf("AC-6: mong co payment_id")
	}
}
