package httpadapter_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	httpadapter "github.com/eventflow/eventflow/services/payment/internal/adapter/http"
	"github.com/eventflow/eventflow/services/payment/internal/app"
	"github.com/eventflow/eventflow/services/payment/internal/domain"
)

var errBackend = errors.New("backend down")

func do(mux *http.ServeMux, req *http.Request) *httptest.ResponseRecorder {
	rr := httptest.NewRecorder()
	mux.ServeHTTP(rr, req)
	return rr
}

func TestEdges_InitiatePayment_ErrorMapping(t *testing.T) {
	tests := []struct {
		err  error
		want int
	}{
		{domain.ErrOrderNotFound, http.StatusNotFound},
		{domain.ErrOrderNotHeld, http.StatusConflict},
		{domain.ErrCurrencyMismatch, http.StatusUnprocessableEntity},
		{domain.ErrUnsupportedProvider, http.StatusBadRequest},
		{domain.ErrProviderDisabled, http.StatusBadRequest},
		{domain.ErrInvalidInput, http.StatusBadRequest},
		{errBackend, http.StatusServiceUnavailable},
	}
	for _, tt := range tests {
		t.Run(tt.err.Error(), func(t *testing.T) {
			mux := setupTestServer(&mockInitiator{fn: func(context.Context, app.InitiatePaymentInput) (app.InitiatePaymentOutput, error) {
				return app.InitiatePaymentOutput{}, tt.err
			}}, &mockGetter{}, &mockLister{})
			req := httptest.NewRequest(http.MethodPost, "/v1/events/ev-1/payments", strings.NewReader(`{"order_id":"o1","amount":1000,"method":"sandbox"}`))
			withBuyer(req)
			if rr := do(mux, req); rr.Code != tt.want {
				t.Fatalf("code=%d want %d body=%s", rr.Code, tt.want, rr.Body.String())
			}
		})
	}
}

func TestEdges_InitiatePayment_NoIdentity_401_BadJSON_400(t *testing.T) {
	called := false
	mux := setupTestServer(&mockInitiator{fn: func(context.Context, app.InitiatePaymentInput) (app.InitiatePaymentOutput, error) {
		called = true
		return app.InitiatePaymentOutput{}, nil
	}}, &mockGetter{}, &mockLister{})
	rr := do(mux, httptest.NewRequest(http.MethodPost, "/v1/events/ev-1/payments", strings.NewReader(`{}`)))
	if rr.Code != http.StatusUnauthorized || called {
		t.Fatalf("code=%d called=%v", rr.Code, called)
	}
	req := httptest.NewRequest(http.MethodPost, "/v1/events/ev-1/payments", strings.NewReader(`{bad`))
	withBuyer(req)
	if rr := do(mux, req); rr.Code != http.StatusBadRequest || called {
		t.Fatalf("code=%d called=%v", rr.Code, called)
	}
}

func TestEdges_InitiatePayment_ClientIPFromForwardedFor(t *testing.T) {
	var got app.InitiatePaymentInput
	mux := setupTestServer(&mockInitiator{fn: func(_ context.Context, in app.InitiatePaymentInput) (app.InitiatePaymentOutput, error) {
		got = in
		return app.InitiatePaymentOutput{PaymentID: "p1"}, nil
	}}, &mockGetter{}, &mockLister{})
	req := httptest.NewRequest(http.MethodPost, "/v1/events/ev-1/payments", strings.NewReader(`{"order_id":"o1","amount":1000,"method":" VNPay "}`))
	withBuyer(req)
	req.Header.Set("X-Forwarded-For", "203.0.113.9")
	req.Header.Set("Idempotency-Key", "idem-1")
	if rr := do(mux, req); rr.Code != http.StatusOK {
		t.Fatalf("code=%d", rr.Code)
	}
	if got.ClientIP != "203.0.113.9" || got.Method != domain.ProviderVNPay || got.EventID != "ev-1" || got.IdempotencyKey != "idem-1" || got.IdentityID == "" {
		t.Fatalf("input = %+v", got)
	}
}

func TestEdges_GetPayment_NotFound_404(t *testing.T) {
	mux := setupTestServer(&mockInitiator{}, &mockGetter{fn: func(context.Context, string) (domain.Payment, error) {
		return domain.Payment{}, errBackend
	}}, &mockLister{})
	if rr := do(mux, httptest.NewRequest(http.MethodGet, "/v1/payments/nope", nil)); rr.Code != http.StatusNotFound {
		t.Fatalf("code=%d", rr.Code)
	}
}

func TestEdges_Webhook_ErrorMapping(t *testing.T) {
	tests := []struct {
		err  error
		want int
	}{
		{domain.ErrUnsupportedProvider, http.StatusBadRequest},
		{domain.ErrProviderDisabled, http.StatusBadRequest},
		{domain.ErrAmountMismatch, http.StatusUnprocessableEntity},
		{domain.ErrOrderNotHeld, http.StatusConflict},
		{errBackend, http.StatusInternalServerError},
	}
	for _, tt := range tests {
		t.Run(tt.err.Error(), func(t *testing.T) {
			mux := setupTestServer(&mockInitiator{}, &mockGetter{}, &mockLister{}, &mockProcessor{fn: func(context.Context, app.ProcessWebhookInput) (domain.WebhookProcessResult, error) {
				return domain.WebhookProcessResult{}, tt.err
			}})
			rr := do(mux, httptest.NewRequest(http.MethodPost, "/v1/payments/webhook/sandbox", strings.NewReader(`{}`)))
			if rr.Code != tt.want {
				t.Fatalf("code=%d want %d body=%s", rr.Code, tt.want, rr.Body.String())
			}
			if tt.err == domain.ErrOrderNotHeld && strings.Contains(rr.Body.String(), "CANCELLED") {
				t.Fatal("must not leak order status")
			}
		})
	}
}

func TestEdges_Webhook_ParamExtraction(t *testing.T) {
	tests := []struct {
		name    string
		method  string
		target  string
		body    string
		headers map[string]string
		check   func(t *testing.T, in app.ProcessWebhookInput)
	}{
		{"form body", http.MethodPost, "/v1/payments/webhook/VNPay", "vnp_TxnRef=abc&vnp_Amount=100", nil,
			func(t *testing.T, in app.ProcessWebhookInput) {
				if in.Provider != domain.ProviderVNPay || in.Params["vnp_TxnRef"] != "abc" || in.Params["vnp_Amount"] != "100" {
					t.Fatalf("input = %+v", in)
				}
			}},
		{"query wins over body", http.MethodPost, "/v1/payments/webhook/sandbox?order_id=q", `{"order_id":"b","other":"x"}`, nil,
			func(t *testing.T, in app.ProcessWebhookInput) {
				if in.Params["order_id"] != "q" || in.Params["other"] != "x" {
					t.Fatalf("params = %+v", in.Params)
				}
			}},
		{"stripe signature header", http.MethodPost, "/v1/payments/webhook/stripe", `{}`, map[string]string{"Stripe-Signature": "t=1,v1=ab"},
			func(t *testing.T, in app.ProcessWebhookInput) {
				if in.Params["signature"] != "t=1,v1=ab" || in.Params["stripe-signature"] != "t=1,v1=ab" {
					t.Fatalf("params = %+v", in.Params)
				}
			}},
		{"x-signature does not override body signature", http.MethodPost, "/v1/payments/webhook/momo", `{"signature":"body-sig"}`, map[string]string{"X-Signature": "hdr-sig"},
			func(t *testing.T, in app.ProcessWebhookInput) {
				if in.Params["signature"] != "body-sig" {
					t.Fatalf("params = %+v", in.Params)
				}
			}},
		{"x-signature used when absent", http.MethodPost, "/v1/payments/webhook/momo", `{}`, map[string]string{"X-Signature": "hdr-sig"},
			func(t *testing.T, in app.ProcessWebhookInput) {
				if in.Params["signature"] != "hdr-sig" {
					t.Fatalf("params = %+v", in.Params)
				}
			}},
		{"trace id from request id fallback", http.MethodGet, "/v1/payments/webhook/sandbox", "", map[string]string{"X-Request-ID": "req-7"},
			func(t *testing.T, in app.ProcessWebhookInput) {
				if in.TraceID != "req-7" {
					t.Fatalf("trace = %q", in.TraceID)
				}
			}},
		{"trace id header preferred", http.MethodGet, "/v1/payments/webhook/sandbox", "", map[string]string{"X-Trace-ID": "tr-1", "X-Request-ID": "req-7"},
			func(t *testing.T, in app.ProcessWebhookInput) {
				if in.TraceID != "tr-1" {
					t.Fatalf("trace = %q", in.TraceID)
				}
			}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got app.ProcessWebhookInput
			mux := setupTestServer(&mockInitiator{}, &mockGetter{}, &mockLister{}, &mockProcessor{fn: func(_ context.Context, in app.ProcessWebhookInput) (domain.WebhookProcessResult, error) {
				got = in
				return domain.WebhookProcessResult{Success: true}, nil
			}})
			var body io.Reader
			if tt.body != "" {
				body = strings.NewReader(tt.body)
			}
			req := httptest.NewRequest(tt.method, tt.target, body)
			for k, v := range tt.headers {
				req.Header.Set(k, v)
			}
			if rr := do(mux, req); rr.Code != http.StatusOK {
				t.Fatalf("code=%d body=%s", rr.Code, rr.Body.String())
			}
			tt.check(t, got)
		})
	}
}

func newFullMux(rep httpadapter.InboxReplayer, rec httpadapter.StaleOrderReconciler, ref httpadapter.EventRefunder) *http.ServeMux {
	log := slog.New(slog.NewJSONHandler(io.Discard, nil))
	h := httpadapter.NewHandler(&mockInitiator{}, &mockGetter{}, &mockLister{}, &mockProcessor{}, log).
		WithInboxReplayer(rep).WithOrderReconciler(rec).WithEventRefunder(ref)
	mux := http.NewServeMux()
	h.Routes(mux, nil)
	return mux
}

func TestEdges_LimitQueryParsing(t *testing.T) {
	var replayLimit, staleLimit, reconLimit int
	mux := newFullMux(
		&mockReplayer{
			executeFn: func(_ context.Context, l int) (domain.ReplayInboxResult, error) {
				replayLimit = l
				return domain.ReplayInboxResult{}, nil
			},
			staleFn: func(_ context.Context, l int) ([]domain.StaleInboxRecord, error) { staleLimit = l; return nil, nil },
		},
		&mockReconciler{executeFn: func(_ context.Context, l int) (domain.ReconciliationResult, error) {
			reconLimit = l
			return domain.ReconciliationResult{}, nil
		}},
		&mockRefunder{},
	)
	for _, tc := range []struct {
		q    string
		want int
	}{{"?limit=7", 7}, {"?limit=abc", 50}, {"?limit=-3", 50}, {"", 50}} {
		do(mux, httptest.NewRequest(http.MethodPost, "/v1/payments/inbox/replay"+tc.q, nil))
		do(mux, httptest.NewRequest(http.MethodGet, "/v1/payments/inbox/stale"+tc.q, nil))
		do(mux, httptest.NewRequest(http.MethodPost, "/internal/reconcile"+tc.q, nil))
		if replayLimit != tc.want || staleLimit != tc.want || reconLimit != tc.want {
			t.Fatalf("query %q: replay=%d stale=%d recon=%d want %d", tc.q, replayLimit, staleLimit, reconLimit, tc.want)
		}
	}
}

func TestEdges_RefundEvent_BodyAndTraceForwarded_ErrorMapping(t *testing.T) {
	var got app.RefundCancelledEventInput
	var retErr error
	mux := newFullMux(&mockReplayer{}, &mockReconciler{}, &mockRefunder{executeFn: func(_ context.Context, in app.RefundCancelledEventInput) (app.RefundCancelledEventOutput, error) {
		got = in
		return app.RefundCancelledEventOutput{EventID: in.EventID}, retErr
	}})
	req := httptest.NewRequest(http.MethodPost, "/internal/events/ev-9/refund", strings.NewReader(`{"reason":"storm","batch_size":3}`))
	req.Header.Set("X-Trace-ID", "tr-5")
	if rr := do(mux, req); rr.Code != http.StatusOK {
		t.Fatalf("code=%d", rr.Code)
	}
	if got.EventID != "ev-9" || got.Reason != "storm" || got.BatchSize != 3 || got.TraceID != "tr-5" {
		t.Fatalf("input = %+v", got)
	}
	// No body and no trace header: a trace id is generated.
	do(mux, httptest.NewRequest(http.MethodPost, "/internal/events/ev-9/refund", nil))
	if !strings.HasPrefix(got.TraceID, "refund-http-ev-9-") || got.Reason != "" {
		t.Fatalf("input = %+v", got)
	}
	retErr = domain.ErrInvalidInput
	if rr := do(mux, httptest.NewRequest(http.MethodPost, "/internal/events/ev-9/refund", nil)); rr.Code != http.StatusBadRequest {
		t.Fatalf("invalid input: code=%d", rr.Code)
	}
	retErr = errBackend
	if rr := do(mux, httptest.NewRequest(http.MethodPost, "/internal/events/ev-9/refund", nil)); rr.Code != http.StatusInternalServerError {
		t.Fatalf("backend error: code=%d", rr.Code)
	}
}
