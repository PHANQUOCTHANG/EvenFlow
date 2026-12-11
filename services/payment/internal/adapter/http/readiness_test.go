package httpadapter_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/eventflow/eventflow/libs/go/httpx"
	httpadapter "github.com/eventflow/eventflow/services/payment/internal/adapter/http"
)

func TestHandler_HealthAndReadiness(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))

	t.Run("200 khi cac phu thuoc san sang", func(t *testing.T) {
		h := httpadapter.NewHandler(&mockInitiator{}, &mockGetter{}, &mockLister{}, &mockProcessor{}, log).
			WithReadiness(func(context.Context) error { return nil })
		mux := http.NewServeMux()
		h.HealthRoutes(mux)

		for _, path := range []string{"/healthz", "/readyz"} {
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
			if rec.Code != http.StatusOK {
				t.Fatalf("%s got %d, want 200", path, rec.Code)
			}
		}
	})

	t.Run("readyz tra 503 khi db loi nhung healthz van 200", func(t *testing.T) {
		h := httpadapter.NewHandler(&mockInitiator{}, &mockGetter{}, &mockLister{}, &mockProcessor{}, log).
			WithReadiness(httpx.Check(func(context.Context) error { return errors.New("pg down") }))
		mux := http.NewServeMux()
		h.HealthRoutes(mux)

		recReady := httptest.NewRecorder()
		mux.ServeHTTP(recReady, httptest.NewRequest(http.MethodGet, "/readyz", nil))
		if recReady.Code != http.StatusServiceUnavailable {
			t.Fatalf("/readyz got %d, want 503", recReady.Code)
		}

		recLive := httptest.NewRecorder()
		mux.ServeHTTP(recLive, httptest.NewRequest(http.MethodGet, "/healthz", nil))
		if recLive.Code != http.StatusOK {
			t.Fatalf("/healthz got %d, want 200", recLive.Code)
		}
	})
}
