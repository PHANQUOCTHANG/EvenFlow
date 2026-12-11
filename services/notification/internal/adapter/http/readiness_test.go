package http

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHandler_Readyz(t *testing.T) {
	t.Run("200 khi khong loi va healthz giu dinh dang JSON", func(t *testing.T) {
		h, _, _ := setupHTTPTest()
		h.WithReadiness(func(context.Context) error { return nil })
		mux := http.NewServeMux()
		h.RegisterRoutes(mux)

		recReady := httptest.NewRecorder()
		mux.ServeHTTP(recReady, httptest.NewRequest(http.MethodGet, "/readyz", nil))
		if recReady.Code != http.StatusOK {
			t.Fatalf("/readyz got %d, want 200", recReady.Code)
		}

		recLive := httptest.NewRecorder()
		mux.ServeHTTP(recLive, httptest.NewRequest(http.MethodGet, "/healthz", nil))
		if recLive.Code != http.StatusOK {
			t.Fatalf("/healthz got %d, want 200", recLive.Code)
		}
		var body map[string]string
		_ = json.NewDecoder(recLive.Body).Decode(&body)
		if body["status"] != "ok" {
			t.Fatalf("expected JSON status ok, got %v", body)
		}
	})

	t.Run("503 khi db hoac amqp hong", func(t *testing.T) {
		h, _, _ := setupHTTPTest()
		h.WithReadiness(
			func(context.Context) error { return nil },
			func(context.Context) error { return errors.New("amqp disconnected") },
		)
		mux := http.NewServeMux()
		h.RegisterRoutes(mux)

		recReady := httptest.NewRecorder()
		mux.ServeHTTP(recReady, httptest.NewRequest(http.MethodGet, "/readyz", nil))
		if recReady.Code != http.StatusServiceUnavailable {
			t.Fatalf("/readyz got %d, want 503", recReady.Code)
		}
	})
}
