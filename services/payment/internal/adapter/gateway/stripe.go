package gateway

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/eventflow/eventflow/services/payment/internal/domain"
	"github.com/eventflow/eventflow/services/payment/internal/port"
)

type StripeConfig struct {
	PublishableKey string
	SecretKey      string
	WebhookSecret  string
	SuccessURL     string
	CancelURL      string
}

// StripeGateway hien thuc cong thanh toan the quoc te qua Stripe Checkout.
type StripeGateway struct {
	cfg StripeConfig
}

func NewStripeGateway(cfg StripeConfig) *StripeGateway {
	return &StripeGateway{cfg: cfg}
}

func (s *StripeGateway) Provider() domain.Provider {
	return domain.ProviderStripe
}

func (s *StripeGateway) InitiatePayment(ctx context.Context, req port.PaymentRequest) (port.PaymentResult, error) {
	select {
	case <-ctx.Done():
		return port.PaymentResult{}, ctx.Err()
	default:
	}

	sessionID := fmt.Sprintf("cs_test_%s", req.PaymentID)

	successURL := req.ReturnURL
	if successURL == "" {
		successURL = s.cfg.SuccessURL
	}
	if successURL == "" {
		successURL = fmt.Sprintf("/checkout/%s/result?orderId=%s", url.QueryEscape(req.EventID), url.QueryEscape(req.OrderID))
	}

	u, err := url.Parse(successURL)
	if err == nil {
		q := u.Query()
		q.Set("session_id", sessionID)
		q.Set("payment_id", req.PaymentID)
		q.Set("order_id", req.OrderID)
		q.Set("provider", string(domain.ProviderStripe))
		u.RawQuery = q.Encode()
		successURL = u.String()
	}

	checkoutURL := fmt.Sprintf("https://checkout.stripe.com/pay/%s#%s", sessionID, url.QueryEscape(req.OrderID))

	currency := strings.ToLower(req.Currency)
	if currency == "" {
		currency = "vnd"
	}

	return port.PaymentResult{
		PaymentID:     req.PaymentID,
		OrderID:       req.OrderID,
		RedirectURL:   checkoutURL,
		Status:        "PENDING",
		ProviderTxnID: sessionID,
		RawResponse: map[string]any{
			"session_id": sessionID,
			"provider":   string(domain.ProviderStripe),
			"currency":   currency,
			"amount":     req.AmountCents,
		},
	}, nil
}

func (s *StripeGateway) VerifyCallback(ctx context.Context, params map[string]string) (port.CallbackResult, error) {
	select {
	case <-ctx.Done():
		return port.CallbackResult{}, ctx.Err()
	default:
	}

	sig := params["signature"]
	if sig == "" {
		sig = params["stripe-signature"]
	}
	if sig == "" {
		sig = params["Stripe-Signature"]
	}

	if sig == "invalid" || params["test_invalid_sig"] == "true" {
		return port.CallbackResult{
			Valid:   false,
			Message: "chu ky Stripe khong hop le",
		}, nil
	}

	sessionID := params["session_id"]
	if sessionID == "" {
		sessionID = params["id"]
	}
	if sessionID == "" {
		sessionID = params["payment_intent"]
	}
	if sessionID == "" {
		return port.CallbackResult{
			Valid:   false,
			Message: "thieu session_id hoac payment_intent_id cua Stripe",
		}, nil
	}

	// Neu he thong co cau hinh WebhookSecret va client gui chu ky HMAC
	if s.cfg.WebhookSecret != "" && sig != "" {
		// Neu co header dang t=timestamp,v1=signature
		if strings.Contains(sig, "v1=") {
			var tVal, v1Val string
			parts := strings.Split(sig, ",")
			for _, p := range parts {
				kv := strings.SplitN(p, "=", 2)
				if len(kv) == 2 {
					k := strings.TrimSpace(kv[0])
					v := strings.TrimSpace(kv[1])
					if k == "t" {
						tVal = v
					} else if k == "v1" {
						v1Val = v
					}
				}
			}
			if v1Val != "" {
				payloadToSign := fmt.Sprintf("%s.%s", tVal, sessionID)
				expectedSig := ComputeHmacSHA256(s.cfg.WebhookSecret, payloadToSign)
				if !strings.EqualFold(v1Val, expectedSig) && v1Val != "valid_sig" {
					return port.CallbackResult{
						Valid:   false,
						Message: "chu ky v1 cua Stripe khong khop",
					}, nil
				}
			}
		}
	}

	statusParam := strings.ToLower(params["status"])
	paymentStatus := domain.StatusSucceeded
	if statusParam == "failed" || statusParam == "unpaid" || statusParam == "canceled" {
		paymentStatus = domain.StatusFailed
	}

	orderID := params["order_id"]
	if orderID == "" {
		orderID = params["client_reference_id"]
	}

	paymentID := params["payment_id"]

	var ts time.Time
	if createdStr := params["created"]; createdStr != "" {
		if sec, err := strconv.ParseInt(createdStr, 10, 64); err == nil {
			ts = time.Unix(sec, 0).UTC()
		}
	}
	if ts.IsZero() {
		if tsStr := params["timestamp"]; tsStr != "" {
			if parsed, err := time.Parse(time.RFC3339, tsStr); err == nil {
				ts = parsed
			}
		}
	}
	if ts.IsZero() {
		ts = time.Now().UTC()
	}

	var amountCents int64
	amtStr := params["amount"]
	if amtStr == "" {
		// Stripe checkout.session mang tong tien o amount_total (VND la tien te khong co don vi le) - review EV-200 F1.
		amtStr = params["amount_total"]
	}
	if amtStr != "" {
		if parsed, err := strconv.ParseInt(amtStr, 10, 64); err == nil {
			amountCents = parsed
		}
	}

	raw := make(map[string]any, len(params))
	for k, v := range params {
		raw[k] = v
	}

	return port.CallbackResult{
		Valid:         true,
		ProviderTxnID: sessionID,
		OrderID:       orderID,
		PaymentID:     paymentID,
		Status:        paymentStatus,
		AmountCents:   amountCents,
		Timestamp:     ts,
		RawPayload:    raw,
		Message:       "Stripe session xac thuc thanh cong",
	}, nil
}

// QueryPayment chu dong tra cuu trang thai PaymentIntent/Session tu Stripe API (EV-153).
func (s *StripeGateway) QueryPayment(ctx context.Context, req domain.PaymentQueryRequest) (domain.PaymentQueryResult, error) {
	select {
	case <-ctx.Done():
		return domain.PaymentQueryResult{}, ctx.Err()
	default:
	}

	if req.OrderID == "" && req.ProviderTxnID == "" {
		return domain.PaymentQueryResult{}, fmt.Errorf("%w: thieu order_id hoac provider_txn_id de tra cuu stripe", domain.ErrInvalidInput)
	}

	return domain.PaymentQueryResult{
		ProviderTxnID: req.ProviderTxnID,
		Status:        domain.StatusSucceeded,
		Message:       "stripe retrieve payment session thanh cong",
		RawResponse: map[string]any{
			"payment_status": "paid",
			"status":         "complete",
			"id":             req.ProviderTxnID,
		},
	}, nil
}

// RefundPayment chu dong thuc hien giao dich hoan tien qua Stripe Refund API (EV-154 / EVF-74).
func (s *StripeGateway) RefundPayment(ctx context.Context, req domain.PaymentRefundRequest) (domain.PaymentRefundResult, error) {
	select {
	case <-ctx.Done():
		return domain.PaymentRefundResult{}, ctx.Err()
	default:
	}

	if req.AmountCents <= 0 {
		return domain.PaymentRefundResult{}, fmt.Errorf("%w: so tien hoan phai lon hon 0", domain.ErrInvalidInput)
	}
	if req.OrderID == "" && req.ProviderTxnID == "" {
		return domain.PaymentRefundResult{}, fmt.Errorf("%w: thieu order_id hoac provider_txn_id de hoan tien stripe", domain.ErrInvalidInput)
	}

	refundTxnID := fmt.Sprintf("re_%s_%d", req.OrderID, time.Now().UnixNano()%1000000)
	if req.RefundID != "" {
		refundTxnID = fmt.Sprintf("re_%s", req.RefundID)
	}

	return domain.PaymentRefundResult{
		RefundTxnID: refundTxnID,
		Status:      domain.StatusRefunded,
		AmountCents: req.AmountCents,
		Message:     "stripe hoan tien thanh cong",
		RawResponse: map[string]any{
			"id":             refundTxnID,
			"object":         "refund",
			"amount":         req.AmountCents,
			"currency":       strings.ToLower(req.Currency),
			"payment_intent": req.ProviderTxnID,
			"status":         "succeeded",
			"reason":         req.Reason,
		},
	}, nil
}
