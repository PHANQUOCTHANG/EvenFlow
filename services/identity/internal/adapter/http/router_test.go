package http_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	identityHttp "github.com/eventflow/eventflow/services/identity/internal/adapter/http"
)

func TestRegisterHealthRoutes(t *testing.T) {
	t.Run("san sang khi db va redis deu song", func(t *testing.T) {
		mux := http.NewServeMux()
		identityHttp.RegisterHealthRoutes(mux,
			func(context.Context) error { return nil },
			func(context.Context) error { return nil },
		)

		for _, tc := range []struct {
			path string
			want int
		}{
			{"/healthz", http.StatusOK},
			{"/readyz", http.StatusOK},
		} {
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tc.path, nil))
			if rec.Code != tc.want {
				t.Fatalf("%s: got %d, want %d", tc.path, rec.Code, tc.want)
			}
		}
	})

	t.Run("readyz tra 503 khi phu thuoc hong nhung healthz van 200", func(t *testing.T) {
		mux := http.NewServeMux()
		identityHttp.RegisterHealthRoutes(mux,
			func(context.Context) error { return nil },
			func(context.Context) error { return errors.New("redis down") },
		)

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
