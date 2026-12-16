package gateway_test

import (
	"context"
	"testing"

	"github.com/eventflow/eventflow/services/payment/internal/adapter/gateway"
)

// Review EV-200 F1: callback Stripe mang tong tien o amount_total; thieu no moi webhook Stripe se bi 422.
func TestEV200_R1_Stripe_VerifyCallback_ReadsAmountTotal(t *testing.T) {
	gw := gateway.NewStripeGateway(gateway.StripeConfig{})
	cb, err := gw.VerifyCallback(context.Background(), map[string]string{
		"session_id": "cs_test_amt", "status": "paid", "amount_total": "250000",
	})
	if err != nil || !cb.Valid {
		t.Fatalf("callback phai hop le: valid=%v err=%v", cb.Valid, err)
	}
	if cb.AmountCents != 250000 {
		t.Errorf("mong AmountCents=250000 tu amount_total, nhan %d", cb.AmountCents)
	}
}
