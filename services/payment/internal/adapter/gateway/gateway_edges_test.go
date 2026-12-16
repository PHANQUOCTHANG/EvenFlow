package gateway_test

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/eventflow/eventflow/services/payment/internal/adapter/gateway"
	"github.com/eventflow/eventflow/services/payment/internal/domain"
	"github.com/eventflow/eventflow/services/payment/internal/port"
)

func allGateways() []port.PaymentGateway {
	return []port.PaymentGateway{
		gateway.NewSandboxGateway(gateway.SandboxModeSuccess),
		gateway.NewStripeGateway(gateway.StripeConfig{}),
		gateway.NewMoMoGateway(gateway.MoMoConfig{PartnerCode: "P", AccessKey: "A", SecretKey: "S"}),
		gateway.NewVNPayGateway(gateway.VNPayConfig{TmnCode: "T", HashSecret: "H"}),
	}
}

// A cancelled caller context must abort every gateway call before any work is done.
func TestGateways_CancelledContext_AbortsAllOperations(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	for _, gw := range allGateways() {
		name := string(gw.Provider())
		if _, err := gw.InitiatePayment(ctx, port.PaymentRequest{PaymentID: "p", AmountCents: 1}); !errors.Is(err, context.Canceled) {
			t.Errorf("%s InitiatePayment: want context.Canceled, got %v", name, err)
		}
		if _, err := gw.VerifyCallback(ctx, map[string]string{}); !errors.Is(err, context.Canceled) {
			t.Errorf("%s VerifyCallback: want context.Canceled, got %v", name, err)
		}
		if _, err := gw.QueryPayment(ctx, domain.PaymentQueryRequest{OrderID: "o"}); !errors.Is(err, context.Canceled) {
			t.Errorf("%s QueryPayment: want context.Canceled, got %v", name, err)
		}
		if _, err := gw.RefundPayment(ctx, domain.PaymentRefundRequest{OrderID: "o", AmountCents: 1}); !errors.Is(err, context.Canceled) {
			t.Errorf("%s RefundPayment: want context.Canceled, got %v", name, err)
		}
	}
}

func TestRegistry_DefaultProvider_NormalisesAndFallsBackToSandbox(t *testing.T) {
	if got := gateway.NewRegistry(" VNPay ", nil).DefaultProvider(); got != domain.ProviderVNPay {
		t.Fatalf("default = %q, want vnpay", got)
	}
	if got := gateway.NewRegistry("bogus", nil).DefaultProvider(); got != domain.ProviderSandbox {
		t.Fatalf("invalid default must fall back to sandbox, got %q", got)
	}
}

func TestRegistry_Get_DisabledAndUnregistered(t *testing.T) {
	reg := gateway.NewRegistry(domain.ProviderSandbox, []string{"vnpay"})
	if _, err := reg.Get(domain.ProviderMoMo); !errors.Is(err, domain.ErrProviderDisabled) {
		t.Fatalf("momo not enabled: want ErrProviderDisabled, got %v", err)
	}
	if _, err := reg.Get(domain.ProviderVNPay); !errors.Is(err, domain.ErrUnsupportedProvider) {
		t.Fatalf("vnpay enabled but not registered: want ErrUnsupportedProvider, got %v", err)
	}
	if _, err := reg.Get("nope"); !errors.Is(err, domain.ErrUnsupportedProvider) {
		t.Fatalf("unknown provider: want ErrUnsupportedProvider, got %v", err)
	}
}

func TestSandbox_ModesAndOverrides(t *testing.T) {
	ctx := context.Background()
	sbx := gateway.NewSandboxGateway("") // empty mode defaults to success
	if _, err := sbx.InitiatePayment(ctx, port.PaymentRequest{PaymentID: "p", AmountCents: 10}); err != nil {
		t.Fatalf("default mode must succeed: %v", err)
	}

	sbx.SetMode(gateway.SandboxModeFail)
	if _, err := sbx.InitiatePayment(ctx, port.PaymentRequest{PaymentID: "p", AmountCents: 10}); !errors.Is(err, domain.ErrGatewayCommunication) {
		t.Fatalf("fail mode initiate: want ErrGatewayCommunication, got %v", err)
	}
	q, err := sbx.QueryPayment(ctx, domain.PaymentQueryRequest{OrderID: "o"})
	if err != nil || q.Status != domain.StatusFailed {
		t.Fatalf("fail mode query = %+v err=%v", q, err)
	}
	if _, err := sbx.RefundPayment(ctx, domain.PaymentRefundRequest{OrderID: "o", AmountCents: 5}); !errors.Is(err, domain.ErrRefundFailed) {
		t.Fatalf("fail mode refund: want ErrRefundFailed, got %v", err)
	}

	sbx.SetMode(gateway.SandboxModeDelay)
	if q, _ := sbx.QueryPayment(ctx, domain.PaymentQueryRequest{OrderID: "ord-still-pending"}); q.Status != domain.StatusPending {
		t.Fatalf("delay mode pending order = %s", q.Status)
	}
	if q, _ := sbx.QueryPayment(ctx, domain.PaymentQueryRequest{OrderID: "other"}); q.Status != domain.StatusSucceeded {
		t.Fatalf("delay mode other order = %s", q.Status)
	}

	// Per-order override wins over mode.
	sbx.SetQueryStatus("o-x", domain.StatusPending)
	if q, _ := sbx.QueryPayment(ctx, domain.PaymentQueryRequest{OrderID: "o-x"}); q.Status != domain.StatusPending {
		t.Fatalf("override query = %s", q.Status)
	}
}

func TestSandbox_Refund_Rules(t *testing.T) {
	ctx := context.Background()
	sbx := gateway.NewSandboxGateway(gateway.SandboxModeSuccess)

	if _, err := sbx.RefundPayment(ctx, domain.PaymentRefundRequest{OrderID: "o", AmountCents: 0}); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("zero amount: want ErrInvalidInput, got %v", err)
	}
	res, err := sbx.RefundPayment(ctx, domain.PaymentRefundRequest{OrderID: "o", AmountCents: 500, RefundID: "ref-1"})
	if err != nil || res.Status != domain.StatusRefunded || res.RefundTxnID != "sbx_ref_ref-1" || res.AmountCents != 500 {
		t.Fatalf("res=%+v err=%v", res, err)
	}

	sbx.SetRefundStatus("o-fail", domain.StatusFailed)
	res, err = sbx.RefundPayment(ctx, domain.PaymentRefundRequest{OrderID: "o-fail", AmountCents: 500})
	if err != nil || res.Status != domain.StatusFailed || res.RefundTxnID != "" {
		t.Fatalf("overridden failure: res=%+v err=%v", res, err)
	}
	sbx.SetRefundStatus("o-pending", domain.StatusPending)
	res, err = sbx.RefundPayment(ctx, domain.PaymentRefundRequest{OrderID: "o-pending", PaymentID: "pay-1", AmountCents: 500})
	if err != nil || res.Status != domain.StatusPending || !strings.HasPrefix(res.RefundTxnID, "sbx_ref_pay-1_") {
		t.Fatalf("overridden pending: res=%+v err=%v", res, err)
	}
}

func TestSandbox_VerifyCallback_RejectsMissingTxnAndInvalidSignature(t *testing.T) {
	ctx := context.Background()
	sbx := gateway.NewSandboxGateway(gateway.SandboxModeSuccess)
	for name, p := range map[string]map[string]string{
		"signature invalid":       {"signature": "invalid", "provider_txn_id": "t"},
		"flagged invalid":         {"test_invalid_sig": "true", "provider_txn_id": "t"},
		"missing provider txn id": {"order_id": "o"},
	} {
		cb, err := sbx.VerifyCallback(ctx, p)
		if err != nil || cb.Valid {
			t.Errorf("%s: want invalid callback without error, got %+v err=%v", name, cb, err)
		}
	}
	cb, err := sbx.VerifyCallback(ctx, map[string]string{"transId": "m-1", "order_id": "o"})
	if err != nil || !cb.Valid || cb.ProviderTxnID != "m-1" {
		t.Fatalf("transId fallback: %+v err=%v", cb, err)
	}
}

func TestStripe_VerifyCallback(t *testing.T) {
	ctx := context.Background()
	const secret = "whsec_test"
	gw := gateway.NewStripeGateway(gateway.StripeConfig{WebhookSecret: secret})
	created := time.Date(2026, 11, 1, 8, 0, 0, 0, time.UTC)

	good := "t=1700000000,v1=" + gateway.ComputeHmacSHA256(secret, "1700000000.cs_1")
	cb, err := gw.VerifyCallback(ctx, map[string]string{
		"Stripe-Signature": good, "id": "cs_1", "client_reference_id": "ord-7", "status": "canceled",
		"created": strconv.FormatInt(created.Unix(), 10), "amount_total": "250000",
	})
	if err != nil || !cb.Valid {
		t.Fatalf("valid HMAC rejected: %+v err=%v", cb, err)
	}
	if cb.ProviderTxnID != "cs_1" || cb.OrderID != "ord-7" || cb.Status != domain.StatusFailed || cb.AmountCents != 250000 || !cb.Timestamp.Equal(created) {
		t.Fatalf("cb = %+v", cb)
	}

	bad := "t=1700000000,v1=" + strings.Repeat("0", 64)
	cb, err = gw.VerifyCallback(ctx, map[string]string{"signature": bad, "session_id": "cs_1"})
	if err != nil || cb.Valid {
		t.Fatalf("forged HMAC must be rejected: %+v err=%v", cb, err)
	}

	cb, _ = gw.VerifyCallback(ctx, map[string]string{"signature": "invalid", "session_id": "cs_1"})
	if cb.Valid {
		t.Fatal("literal invalid signature must be rejected")
	}
	cb, _ = gw.VerifyCallback(ctx, map[string]string{"stripe-signature": "x"})
	if cb.Valid {
		t.Fatal("missing session id must be rejected")
	}

	cb, _ = gw.VerifyCallback(ctx, map[string]string{"payment_intent": "pi_1", "timestamp": "2026-11-02T00:00:00Z", "amount": "100", "status": "unpaid"})
	if !cb.Valid || cb.ProviderTxnID != "pi_1" || cb.Status != domain.StatusFailed || cb.AmountCents != 100 || cb.Timestamp.Day() != 2 {
		t.Fatalf("payment_intent fallback: %+v", cb)
	}
}

func TestStripe_InitiatePayment_DefaultsAndURLs(t *testing.T) {
	ctx := context.Background()
	res, err := gateway.NewStripeGateway(gateway.StripeConfig{}).InitiatePayment(ctx, port.PaymentRequest{
		EventID: "ev 1", OrderID: "ord-1", PaymentID: "pay-1", AmountCents: 1000,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(res.RedirectURL, "cs_test_pay-1") || !strings.Contains(res.ProviderTxnID, "cs_test_pay-1") {
		t.Fatalf("res = %+v", res)
	}
	res, err = gateway.NewStripeGateway(gateway.StripeConfig{SuccessURL: "https://shop.example/ok"}).InitiatePayment(ctx, port.PaymentRequest{
		OrderID: "ord-1", PaymentID: "pay-2", AmountCents: 1000, Currency: "USD",
	})
	if err != nil || res.Status == "" {
		t.Fatalf("res=%+v err=%v", res, err)
	}
}
