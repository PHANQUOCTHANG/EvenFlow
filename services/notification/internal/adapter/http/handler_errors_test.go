package http

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/eventflow/eventflow/services/notification/internal/adapter/sender"
	"github.com/eventflow/eventflow/services/notification/internal/adapter/store"
	"github.com/eventflow/eventflow/services/notification/internal/adapter/template"
	"github.com/eventflow/eventflow/services/notification/internal/app"
	"github.com/eventflow/eventflow/services/notification/internal/domain"
)

type brokenStore struct{ *store.MemoryNotificationStore }

var errStoreDown = errors.New("store down")

func (brokenStore) CheckOrSetDedup(context.Context, string, domain.Notification) (bool, error) {
	return false, errStoreDown
}

func (brokenStore) GetHistoryByOrderID(context.Context, string) ([]domain.Notification, error) {
	return nil, errStoreDown
}

func setupBrokenStoreMux() *http.ServeMux {
	st := brokenStore{store.NewMemoryNotificationStore()}
	em, sm := sender.NewMockEmailSender(), sender.NewMockSMSSender()
	r, _ := template.NewGoTemplateRenderer()
	h := NewNotificationHandler(
		app.NewProcessOrderPaidUseCase(em, sm, r, st, nil),
		app.NewProcessTicketIssuedUseCase(em, sm, r, st, nil),
		app.NewProcessRefundUseCase(em, sm, r, st, nil),
		app.NewGetNotificationHistoryUseCase(st),
	)
	mux := http.NewServeMux()
	h.RegisterRoutes(mux)
	return mux
}

func postSend(mux *http.ServeMux, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/v1/notifications/send", bytes.NewReader([]byte(body)))
	rr := httptest.NewRecorder()
	mux.ServeHTTP(rr, req)
	return rr
}

// Invalid payloads (missing identity / no recipient) are client errors, not 500s.
func TestHandler_ManualSend_InvalidPayload_Is400(t *testing.T) {
	_, mux, _ := setupHTTPTest()
	for name, body := range map[string]string{
		"order.paid missing identity": `{"event_type":"order.paid","order_id":"o1","recipient_email":"a@example.com"}`,
		"order.paid no recipient":     `{"event_type":"order.paid","order_id":"o1","identity_id":"u1"}`,
		"ticket.issued no recipient":  `{"event_type":"ticket.issued","order_id":"o1","identity_id":"u1"}`,
		"refund missing identity":     `{"event_type":"payment.refunded","order_id":"o1","recipient_phone":"0912345678"}`,
	} {
		t.Run(name, func(t *testing.T) {
			rr := postSend(mux, body)
			if rr.Code != http.StatusBadRequest || !strings.Contains(rr.Body.String(), `"error"`) {
				t.Fatalf("code=%d body=%s", rr.Code, rr.Body.String())
			}
		})
	}
}

func TestHandler_ManualSend_InfraFailure_Is500(t *testing.T) {
	mux := setupBrokenStoreMux()
	rr := postSend(mux, `{"event_type":"ticketing.ticket.issued","order_id":"o1","identity_id":"u1","recipient_email":"a@example.com"}`)
	if rr.Code != http.StatusInternalServerError || !strings.Contains(rr.Body.String(), errStoreDown.Error()) {
		t.Fatalf("code=%d body=%s", rr.Code, rr.Body.String())
	}
}

func TestHandler_GetHistory_StoreError_Is500(t *testing.T) {
	mux := setupBrokenStoreMux()
	req := httptest.NewRequest(http.MethodGet, "/v1/notifications/history/ord-1", nil)
	rr := httptest.NewRecorder()
	mux.ServeHTTP(rr, req)
	if rr.Code != http.StatusInternalServerError {
		t.Fatalf("code=%d body=%s", rr.Code, rr.Body.String())
	}
}

func TestHandler_GetHistory_BlankOrderID_Is400(t *testing.T) {
	_, mux, _ := setupHTTPTest()
	req := httptest.NewRequest(http.MethodGet, "/v1/notifications/history/%20", nil)
	rr := httptest.NewRecorder()
	mux.ServeHTTP(rr, req)
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("code=%d body=%s", rr.Code, rr.Body.String())
	}
}
