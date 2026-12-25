package gateway_test

// EV-200 AC-3 (sandbox): VerifyCallback doc tham so `amount` (VND, so nguyen) va URL redirect kem `amount`.
//
// Gia dinh giao dien: CallbackResult.AmountCents duoc dien tu params["amount"]; thieu => AmountCents == 0 va Valid=true
// (repository tu choi 422); co mat nhung khong phai so nguyen khong am => Valid=false (plan.md muc 3).
// Redirect URL cua InitiatePayment co query `amount=<AmountCents cua PaymentRequest>`.

import (
	"context"
	"net/url"
	"testing"

	"github.com/eventflow/eventflow/services/payment/internal/adapter/gateway"
	"github.com/eventflow/eventflow/services/payment/internal/domain"
	"github.com/eventflow/eventflow/services/payment/internal/port"
)

func TestEV200_AC3_Sandbox_VerifyCallback_ParsesAmount(t *testing.T) {
	gw := gateway.NewSandboxGateway(gateway.SandboxModeSuccess)
	cb, err := gw.VerifyCallback(context.Background(), map[string]string{
		"provider_txn_id": "sbx_txn_1", "order_id": "ord-1", "status": "SUCCESS", "amount": "50000000",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !cb.Valid {
		t.Fatalf("callback phai hop le: %+v", cb)
	}
	if cb.AmountCents != 50000000 {
		t.Errorf("AC-3: mong AmountCents=50000000, nhan %d", cb.AmountCents)
	}
}

func TestEV200_AC3_Sandbox_VerifyCallback_MissingAmountIsZeroButValid(t *testing.T) {
	gw := gateway.NewSandboxGateway(gateway.SandboxModeSuccess)
	cb, err := gw.VerifyCallback(context.Background(), map[string]string{
		"provider_txn_id": "sbx_txn_2", "order_id": "ord-1", "status": "SUCCESS",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// Thieu amount: callback van hop le nhung AmountCents=0 de repository tu choi bang ErrAmountMismatch (422).
	if !cb.Valid || cb.AmountCents != 0 {
		t.Errorf("AC-3: thieu amount mong Valid=true, AmountCents=0; nhan Valid=%v AmountCents=%d", cb.Valid, cb.AmountCents)
	}
}

// Theo plan.md muc 3: amount co mat nhung khong phai so nguyen khong am => Valid:false.
func TestEV200_AC3_Sandbox_VerifyCallback_InvalidAmountRejected(t *testing.T) {
	gw := gateway.NewSandboxGateway(gateway.SandboxModeSuccess)
	for name, amount := range map[string]string{"not_a_number": "abc", "decimal": "12.5", "negative": "-5"} {
		amount := amount
		t.Run(name, func(t *testing.T) {
			cb, err := gw.VerifyCallback(context.Background(), map[string]string{
				"provider_txn_id": "sbx_txn_2", "order_id": "ord-1", "status": "SUCCESS", "amount": amount,
			})
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if cb.Valid {
				t.Errorf("AC-3: amount %q khong hop le phai bi tu choi (Valid=false), nhan Valid=true AmountCents=%d", amount, cb.AmountCents)
			}
		})
	}
}

func TestEV200_AC3_Sandbox_RedirectURL_ContainsAmount(t *testing.T) {
	gw := gateway.NewSandboxGateway(gateway.SandboxModeSuccess)
	res, err := gw.InitiatePayment(context.Background(), port.PaymentRequest{
		EventID: "ev-1", OrderID: "ord-1", PaymentID: "pay-1", AmountCents: 250000, Currency: "VND",
		ReturnURL: "/checkout/ev-1/result?orderId=ord-1",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	u, perr := url.Parse(res.RedirectURL)
	if perr != nil {
		t.Fatalf("redirect URL khong hop le: %v", perr)
	}
	if got := u.Query().Get("amount"); got != "250000" {
		t.Errorf("AC-3: redirect URL phai kem amount=250000, nhan %q (url=%s)", got, res.RedirectURL)
	}
}

// Regression guard: status/order_id van duoc parse nhu cu.
func TestEV200_AC3_Sandbox_VerifyCallback_StatusUnchanged(t *testing.T) {
	gw := gateway.NewSandboxGateway(gateway.SandboxModeSuccess)
	cb, _ := gw.VerifyCallback(context.Background(), map[string]string{
		"provider_txn_id": "sbx_txn_3", "order_id": "ord-9", "status": "FAILED", "amount": "1",
	})
	if cb.Status != domain.StatusFailed || cb.OrderID != "ord-9" {
		t.Errorf("hoi quy: mong FAILED/ord-9, nhan %s/%s", cb.Status, cb.OrderID)
	}
}
