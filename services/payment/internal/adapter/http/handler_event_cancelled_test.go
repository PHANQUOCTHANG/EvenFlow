package httpadapter_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	httpadapter "github.com/eventflow/eventflow/services/payment/internal/adapter/http"
	"github.com/eventflow/eventflow/services/payment/internal/app"
	"github.com/eventflow/eventflow/services/payment/internal/domain"
)

// EV-154: khoi tao thanh toan cho su kien da huy -> 409 kem ly do, khong phai 503.
func TestHandler_InitiatePayment_EventCancelled_409(t *testing.T) {
	initiator := &mockInitiator{
		fn: func(_ context.Context, _ app.InitiatePaymentInput) (app.InitiatePaymentOutput, error) {
			return app.InitiatePaymentOutput{}, domain.ErrEventCancelled
		},
	}
	mux := setupTestServer(initiator, nil, nil)

	raw, _ := json.Marshal(httpadapter.InitiatePaymentRequest{OrderID: "ord-c", Amount: 100000, Method: "sandbox"})
	req := httptest.NewRequest("POST", "/v1/events/ev-1/payments", bytes.NewReader(raw))
	withBuyer(req)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", "idem-cancelled-1")
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)

	if w.Code != http.StatusConflict {
		t.Fatalf("expected 409, got %d: %s", w.Code, w.Body.String())
	}
	var p struct {
		Type   string `json:"type"`
		Detail string `json:"detail"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &p); err != nil || p.Type != httpadapter.ProblemEventCancelled {
		t.Fatalf("problem type = %q err=%v, muon %q", p.Type, err, httpadapter.ProblemEventCancelled)
	}
	if !strings.Contains(p.Detail, domain.ErrEventCancelled.Error()) {
		t.Fatalf("problem detail thieu ly do su kien da huy: %s", w.Body.String())
	}
}
