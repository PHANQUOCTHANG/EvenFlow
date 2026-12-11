package http_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/eventflow/eventflow/libs/go/httpx"
	adapterHTTP "github.com/eventflow/eventflow/services/event/internal/adapter/http"
	"github.com/eventflow/eventflow/services/event/internal/app"
)

func newHealthRouter(checks ...httpx.Check) http.Handler {
	repo := newTestRepo()
	h := adapterHTTP.NewEventHandler(
		app.NewCreateEventUseCase(repo),
		app.NewUpdateEventUseCase(repo),
		app.NewManageTiersUseCase(repo),
		app.NewTransitionStateUseCase(repo),
		app.NewGetEventUseCase(repo),
	).WithReadiness(checks...)
	return adapterHTTP.NewRouter(h)
}

func TestEventRouter_Readiness(t *testing.T) {
	t.Run("200 khi db ping thanh cong", func(t *testing.T) {
		r := newHealthRouter(func(context.Context) error { return nil })

		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/readyz", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("/readyz got %d, want 200", rec.Code)
		}
	})

	t.Run("503 khi db loi nhung healthz van 200", func(t *testing.T) {
		r := newHealthRouter(func(context.Context) error { return errors.New("postgres down") })

		recReady := httptest.NewRecorder()
		r.ServeHTTP(recReady, httptest.NewRequest(http.MethodGet, "/readyz", nil))
		if recReady.Code != http.StatusServiceUnavailable {
			t.Fatalf("/readyz got %d, want 503", recReady.Code)
		}

		recLive := httptest.NewRecorder()
		r.ServeHTTP(recLive, httptest.NewRequest(http.MethodGet, "/healthz", nil))
		if recLive.Code != http.StatusOK {
			t.Fatalf("/healthz got %d, want 200", recLive.Code)
		}
	})
}
