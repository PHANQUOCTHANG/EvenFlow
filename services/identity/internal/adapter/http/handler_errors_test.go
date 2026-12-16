package http_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/eventflow/eventflow/libs/go/authx"
	identityHttp "github.com/eventflow/eventflow/services/identity/internal/adapter/http"
	"github.com/eventflow/eventflow/services/identity/internal/domain"
	"github.com/google/uuid"
)

// stubSessions cho phep dat loi/ket qua tuy y cho tung thao tac phien.
type stubSessions struct {
	pair        *domain.TokenPair
	identity    *domain.Identity
	refreshErr  error
	logoutErr   error
	logoutAllEr error
}

func (s stubSessions) Refresh(context.Context, string, *domain.DeviceInfo) (*domain.TokenPair, *domain.Identity, error) {
	return s.pair, s.identity, s.refreshErr
}
func (s stubSessions) Logout(context.Context, string) error { return s.logoutErr }
func (s stubSessions) LogoutAll(context.Context, uuid.UUID) error {
	return s.logoutAllEr
}

func muxWith(s identityHttp.SessionManager, reg domain.DeviceRegistrar) *http.ServeMux {
	h := identityHttp.NewAuthHandler(nil, nil, nil, nil, nil, s, nil)
	if reg != nil {
		h = h.WithDevices(reg)
	}
	mux := http.NewServeMux()
	identityHttp.RegisterRoutes(mux, h, sessionTestSecret, nil)
	return mux
}

func TestLogout_LoiHeThongTra500(t *testing.T) {
	rec := httptest.NewRecorder()
	muxWith(stubSessions{logoutErr: errors.New("db sap")}, nil).ServeHTTP(rec,
		httptest.NewRequest(http.MethodPost, "/api/v1/auth/logout", strings.NewReader(`{"refresh_token":"x"}`)))
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status %d, muon 500", rec.Code)
	}
}

func TestLogout_JSONHongTra400(t *testing.T) {
	rec := httptest.NewRecorder()
	muxWith(stubSessions{}, nil).ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/auth/logout", strings.NewReader(`{`)))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status %d, muon 400", rec.Code)
	}
}

func TestLogoutAll_LoiHeThongVaChuaDangNhap(t *testing.T) {
	rec := httptest.NewRecorder()
	muxWith(stubSessions{logoutAllEr: errors.New("db sap")}, nil).ServeHTTP(rec, authed(http.MethodPost, "/api/v1/auth/logout-all", ""))
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status %d, muon 500", rec.Code)
	}

	// Goi truc tiep handler khi context khong co caller (khong qua Authenticate).
	h := identityHttp.NewAuthHandler(nil, nil, nil, nil, nil, stubSessions{}, nil)
	rec = httptest.NewRecorder()
	h.LogoutAll(rec, httptest.NewRequest(http.MethodPost, "/api/v1/auth/logout-all", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status %d, muon 401", rec.Code)
	}
}

func TestRefresh_LoiHeThongTra500VaPairNilKhongPanic(t *testing.T) {
	rec := httptest.NewRecorder()
	muxWith(stubSessions{refreshErr: errors.New("db sap")}, nil).ServeHTTP(rec,
		httptest.NewRequest(http.MethodPost, "/api/v1/auth/refresh", strings.NewReader(`{"refresh_token":"x"}`)))
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status %d, muon 500", rec.Code)
	}

	rec = httptest.NewRecorder()
	id := &domain.Identity{ID: uuid.New(), Role: domain.RoleBuyer}
	muxWith(stubSessions{identity: id}, nil).ServeHTTP(rec,
		httptest.NewRequest(http.MethodPost, "/api/v1/auth/refresh", strings.NewReader(`{"refresh_token":"x"}`)))
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), "access_token") {
		t.Fatalf("pair nil: status %d body %s", rec.Code, rec.Body)
	}
}

func TestRegisterDevice_ChuaCoRegistrarHoacLoiLaTra401Va500(t *testing.T) {
	// Handler khong gan DeviceRegistrar -> 401 du da dang nhap.
	rec := httptest.NewRecorder()
	muxWith(stubSessions{}, nil).ServeHTTP(rec, authed(http.MethodPost, "/api/v1/auth/devices", `{"fingerprint":"may-A-fingerprint"}`))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status %d, muon 401", rec.Code)
	}
	// Loi khong phai loi thiet bi -> 500.
	rec = httptest.NewRecorder()
	muxWith(stubSessions{}, &fakeRegistrar{err: errors.New("db sap")}).ServeHTTP(rec,
		authed(http.MethodPost, "/api/v1/auth/devices", `{"fingerprint":"may-A-fingerprint"}`))
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status %d, muon 500", rec.Code)
	}
}

func TestAuthenticate_TuChoiHeaderVaClaimSai(t *testing.T) {
	secret := []byte(sessionTestSecret)
	sign := func(sub, role string) string {
		tok, err := authx.SignAccessToken(secret, authx.AccessClaims{
			Subject: sub, Role: role, ID: uuid.NewString(), IssuedAt: time.Now(), ExpiresAt: time.Now().Add(time.Minute),
		})
		if err != nil {
			t.Fatal(err)
		}
		return tok
	}
	cases := []struct{ name, header string }{
		{"khong co scheme Bearer", "Basic abc"},
		{"chi co mot phan", "Bearer"},
		{"sub khong phai UUID", "Bearer " + sign("khong-phai-uuid", "buyer")},
		{"role khong hop le", "Bearer " + sign(uuid.NewString(), "superadmin")},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			called := false
			h := identityHttp.Authenticate(sessionTestSecret)(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { called = true }))
			req := httptest.NewRequest(http.MethodGet, "/x", nil)
			req.Header.Set("Authorization", c.header)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != http.StatusUnauthorized || called {
				t.Fatalf("status %d called=%v, muon 401 va khong goi tiep", rec.Code, called)
			}
		})
	}
}

func TestMiddleware_KhongCoCallerTrongContextTra401(t *testing.T) {
	next := http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Error("khong duoc goi tiep") })
	for name, h := range map[string]http.Handler{
		"RequireRole":       identityHttp.RequireRole(nil, domain.RoleOps)(next),
		"RequirePermission": identityHttp.RequirePermission(nil, domain.PermEventViewApproved)(next),
	} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/x", nil))
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("%s: status %d, muon 401", name, rec.Code)
		}
	}
	rec := httptest.NewRecorder()
	if identityHttp.CheckResourceOwnership(rec, httptest.NewRequest(http.MethodGet, "/x", nil), uuid.New(), nil) || rec.Code != http.StatusUnauthorized {
		t.Fatalf("CheckResourceOwnership khong caller: status %d", rec.Code)
	}
}
