package http_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	identityHttp "github.com/eventflow/eventflow/services/identity/internal/adapter/http"
	"github.com/eventflow/eventflow/services/identity/internal/app"
	"github.com/eventflow/eventflow/services/identity/internal/domain"
	"github.com/google/uuid"
)

type stubRegisterUC struct {
	reqInput app.RequestOTPInput
	reqErr   error
	verInput app.VerifyOTPInput
	verID    *domain.Identity
	verErr   error
}

func (s *stubRegisterUC) RequestOTP(_ context.Context, input app.RequestOTPInput) error {
	s.reqInput = input
	return s.reqErr
}

func (s *stubRegisterUC) VerifyOTP(_ context.Context, input app.VerifyOTPInput) (*domain.Identity, error) {
	s.verInput = input
	return s.verID, s.verErr
}

type stubLoginUC struct {
	gotInput app.LoginInput
	out      *app.LoginOutput
	err      error
}

func (s *stubLoginUC) Execute(_ context.Context, input app.LoginInput) (*app.LoginOutput, error) {
	s.gotInput = input
	return s.out, s.err
}

type stubVNeIDUC struct {
	gotInput app.VNeIDCallbackInput
	err      error
}

func (s *stubVNeIDUC) HandleCallback(_ context.Context, input app.VNeIDCallbackInput) error {
	s.gotInput = input
	return s.err
}

type stubForgotUC struct {
	gotReqID string
	reqErr   error
	gotReset app.ResetPasswordInput
	resetErr error
}

func (s *stubForgotUC) RequestResetOTP(_ context.Context, identifier string) error {
	s.gotReqID = identifier
	return s.reqErr
}

func (s *stubForgotUC) ResetPassword(_ context.Context, input app.ResetPasswordInput) error {
	s.gotReset = input
	return s.resetErr
}

type stubGoogleUC struct {
	gotInput app.GoogleLoginInput
	out      *app.GoogleLoginOutput
	err      error
}

func (s *stubGoogleUC) Execute(_ context.Context, input app.GoogleLoginInput) (*app.GoogleLoginOutput, error) {
	s.gotInput = input
	return s.out, s.err
}

func newFullAuthMux(
	reg app.RegisterUseCase,
	login app.LoginUseCase,
	vneid app.VNeIDUseCase,
	forgot app.ForgotPasswordUseCase,
	google app.GoogleLoginUseCase,
) *http.ServeMux {
	h := identityHttp.NewAuthHandler(reg, login, vneid, forgot, google, &fakeSessions{}, nil)
	mux := http.NewServeMux()
	identityHttp.RegisterRoutes(mux, h, sessionTestSecret, nil)
	return mux
}

func TestRequestOTP_Handler(t *testing.T) {
	t.Run("200 ok va truyen dung identifier", func(t *testing.T) {
		reg := &stubRegisterUC{}
		rec := httptest.NewRecorder()
		newFullAuthMux(reg, nil, nil, nil, nil).ServeHTTP(
			rec,
			httptest.NewRequest(http.MethodPost, "/api/v1/auth/register/request-otp", strings.NewReader(`{"identifier":"user@example.com"}`)),
		)
		if rec.Code != http.StatusOK || reg.reqInput.Identifier != "user@example.com" {
			t.Fatalf("status=%d identifier=%q body=%s", rec.Code, reg.reqInput.Identifier, rec.Body.String())
		}
	})

	cases := []struct {
		name string
		body string
		err  error
		want int
	}{
		{"json hong", `{`, nil, http.StatusBadRequest},
		{"dinh danh khong hop le", `{"identifier":"bad"}`, app.ErrInvalidIdentifier, http.StatusBadRequest},
		{"rate limit", `{"identifier":"a@b.com"}`, app.ErrRateLimited, http.StatusTooManyRequests},
		{"da ton tai", `{"identifier":"a@b.com"}`, domain.ErrIdentityExists, http.StatusConflict},
		{"loi noi bo khong lo", `{"identifier":"a@b.com"}`, errors.New("secret-db-err"), http.StatusInternalServerError},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			newFullAuthMux(&stubRegisterUC{reqErr: c.err}, nil, nil, nil, nil).ServeHTTP(
				rec,
				httptest.NewRequest(http.MethodPost, "/api/v1/auth/register/request-otp", strings.NewReader(c.body)),
			)
			if rec.Code != c.want {
				t.Fatalf("status=%d want=%d body=%s", rec.Code, c.want, rec.Body.String())
			}
			if strings.Contains(rec.Body.String(), "secret-db-err") {
				t.Fatal("khong duoc de lo loi noi bo")
			}
		})
	}
}

func TestVerifyOTP_Handler(t *testing.T) {
	t.Run("201 tao tai khoan thanh cong", func(t *testing.T) {
		email := "buyer@example.com"
		id := uuid.New()
		reg := &stubRegisterUC{
			verID: &domain.Identity{
				ID:        id,
				Email:     &email,
				Role:      domain.RoleBuyer,
				CreatedAt: time.Now().UTC(),
			},
		}
		rec := httptest.NewRecorder()
		newFullAuthMux(reg, nil, nil, nil, nil).ServeHTTP(
			rec,
			httptest.NewRequest(http.MethodPost, "/api/v1/auth/register/verify",
				strings.NewReader(`{"identifier":"buyer@example.com","password":"Password123","otp":"123456"}`)),
		)
		if rec.Code != http.StatusCreated {
			t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
		}
		var resp identityHttp.IdentityResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatal(err)
		}
		if resp.ID != id || resp.Email == nil || *resp.Email != email || resp.Role != string(domain.RoleBuyer) {
			t.Fatalf("resp=%+v", resp)
		}
	})

	cases := []struct {
		name string
		body string
		err  error
		want int
	}{
		{"json hong", `{`, nil, http.StatusBadRequest},
		{"otp sai", `{"identifier":"a@b.com","password":"Password123","otp":"000000"}`, app.ErrInvalidOTP, http.StatusBadRequest},
		{"mat khau ngan", `{"identifier":"a@b.com","password":"123","otp":"123456"}`, app.ErrPasswordTooShort, http.StatusBadRequest},
		{"trung tai khoan", `{"identifier":"a@b.com","password":"Password123","otp":"123456"}`, domain.ErrIdentityExists, http.StatusConflict},
		{"khoa otp qua lan thu", `{"identifier":"a@b.com","password":"Password123","otp":"123456"}`, errors.New("nhập sai quá nhiều lần, mã OTP đã bị vô hiệu hóa. Vui lòng lấy mã mới"), http.StatusTooManyRequests},
		{"loi noi bo", `{"identifier":"a@b.com","password":"Password123","otp":"123456"}`, errors.New("boom"), http.StatusInternalServerError},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			newFullAuthMux(&stubRegisterUC{verErr: c.err}, nil, nil, nil, nil).ServeHTTP(
				rec,
				httptest.NewRequest(http.MethodPost, "/api/v1/auth/register/verify", strings.NewReader(c.body)),
			)
			if rec.Code != c.want {
				t.Fatalf("status=%d want=%d body=%s", rec.Code, c.want, rec.Body.String())
			}
		})
	}
}

func TestLogin_Handler(t *testing.T) {
	t.Run("200 ok va gan IP tu X-Forwarded-For", func(t *testing.T) {
		email := "buyer@example.com"
		id := uuid.New()
		now := time.Now()
		login := &stubLoginUC{
			out: &app.LoginOutput{
				Identity: &domain.Identity{ID: id, Email: &email, Role: domain.RoleBuyer, CreatedAt: now},
				Tokens: &domain.TokenPair{
					AccessToken:      "acc-1",
					AccessExpiresAt:  now.Add(15 * time.Minute),
					RefreshToken:     "ref-1",
					RefreshExpiresAt: now.Add(24 * time.Hour),
				},
			},
		}
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login",
			strings.NewReader(`{"identifier":"buyer@example.com","password":"secret","device_fingerprint":"fp-123456"}`))
		req.Header.Set("X-Forwarded-For", "198.51.100.9, 10.0.0.1")

		rec := httptest.NewRecorder()
		newFullAuthMux(nil, login, nil, nil, nil).ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
		}
		if login.gotInput.Device == nil || login.gotInput.Device.Fingerprint != "fp-123456" || login.gotInput.Device.IP != "198.51.100.9" {
			t.Fatalf("device=%+v", login.gotInput.Device)
		}
		var body map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &body)
		if body["access_token"] != "acc-1" || body["refresh_token"] != "ref-1" || body["token_type"] != "Bearer" {
			t.Fatalf("body=%v", body)
		}
	})

	cases := []struct {
		name string
		body string
		err  error
		want int
	}{
		{"json hong", `{`, nil, http.StatusBadRequest},
		{"fingerprint sai", `{"identifier":"a","password":"b","device_fingerprint":"x"}`, domain.ErrInvalidFingerprint, http.StatusBadRequest},
		{"qua nhieu thiet bi", `{"identifier":"a","password":"b","device_fingerprint":"x"}`, domain.ErrTooManyDevices, http.StatusTooManyRequests},
		{"thieu input", `{"identifier":"","password":""}`, app.ErrInvalidInput, http.StatusBadRequest},
		{"sai mat khau", `{"identifier":"a","password":"wrong"}`, app.ErrInvalidCredentials, http.StatusUnauthorized},
		{"loi he thong", `{"identifier":"a","password":"b"}`, errors.New("pg down"), http.StatusInternalServerError},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			newFullAuthMux(nil, &stubLoginUC{err: c.err}, nil, nil, nil).ServeHTTP(
				rec,
				httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", strings.NewReader(c.body)),
			)
			if rec.Code != c.want {
				t.Fatalf("status=%d want=%d body=%s", rec.Code, c.want, rec.Body.String())
			}
		})
	}
}

func TestGoogleLogin_Handler(t *testing.T) {
	now := time.Now()
	email := "g@example.com"
	google := &stubGoogleUC{
		out: &app.GoogleLoginOutput{
			Identity: &domain.Identity{ID: uuid.New(), Email: &email, Role: domain.RoleBuyer, CreatedAt: now},
			Tokens: &domain.TokenPair{
				AccessToken: "g-acc", AccessExpiresAt: now.Add(15 * time.Minute),
				RefreshToken: "g-ref", RefreshExpiresAt: now.Add(24 * time.Hour),
			},
		},
	}
	rec := httptest.NewRecorder()
	newFullAuthMux(nil, nil, nil, nil, google).ServeHTTP(
		rec,
		httptest.NewRequest(http.MethodPost, "/api/v1/auth/google", strings.NewReader(`{"credential":"id-tok"}`)),
	)
	if rec.Code != http.StatusOK || google.gotInput.IDToken != "id-tok" {
		t.Fatalf("status=%d idToken=%q", rec.Code, google.gotInput.IDToken)
	}

	for _, tc := range []struct {
		body string
		err  error
		want int
	}{
		{`{`, nil, http.StatusBadRequest},
		{`{"credential":"bad"}`, app.ErrInvalidGoogleToken, http.StatusUnauthorized},
		{`{"credential":"err"}`, errors.New("idp down"), http.StatusInternalServerError},
	} {
		rec := httptest.NewRecorder()
		newFullAuthMux(nil, nil, nil, nil, &stubGoogleUC{err: tc.err}).ServeHTTP(
			rec,
			httptest.NewRequest(http.MethodPost, "/api/v1/auth/google", strings.NewReader(tc.body)),
		)
		if rec.Code != tc.want {
			t.Fatalf("status=%d want=%d", rec.Code, tc.want)
		}
	}
}

func TestForgotPassword_RequestAndResetHandlers(t *testing.T) {
	forgot := &stubForgotUC{}
	mux := newFullAuthMux(nil, nil, nil, forgot, nil)

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/auth/forgot-password/request-otp", strings.NewReader(`{"identifier":"u@e.com"}`)))
	if rec.Code != http.StatusOK || forgot.gotReqID != "u@e.com" {
		t.Fatalf("request reset status=%d id=%q", rec.Code, forgot.gotReqID)
	}

	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/auth/forgot-password/reset", strings.NewReader(`{"identifier":"u@e.com","otp":"654321","newPassword":"NewPassword123"}`)))
	if rec.Code != http.StatusOK || forgot.gotReset.OTP != "654321" || forgot.gotReset.NewPassword != "NewPassword123" {
		t.Fatalf("reset status=%d got=%+v", rec.Code, forgot.gotReset)
	}

	reqCases := []struct {
		body string
		err  error
		want int
	}{
		{`{`, nil, http.StatusBadRequest},
		{`{"identifier":"bad"}`, app.ErrInvalidIdentifier, http.StatusBadRequest},
		{`{"identifier":"u@e.com"}`, app.ErrRateLimited, http.StatusTooManyRequests},
		{`{"identifier":"none@e.com"}`, errors.New("tài khoản không tồn tại"), http.StatusNotFound},
		{`{"identifier":"u@e.com"}`, errors.New("db"), http.StatusInternalServerError},
	}
	for _, c := range reqCases {
		rec := httptest.NewRecorder()
		newFullAuthMux(nil, nil, nil, &stubForgotUC{reqErr: c.err}, nil).ServeHTTP(
			rec,
			httptest.NewRequest(http.MethodPost, "/api/v1/auth/forgot-password/request-otp", strings.NewReader(c.body)),
		)
		if rec.Code != c.want {
			t.Fatalf("req err=%v status=%d want=%d", c.err, rec.Code, c.want)
		}
	}

	resetCases := []struct {
		body string
		err  error
		want int
	}{
		{`{`, nil, http.StatusBadRequest},
		{`{"identifier":"u@e.com","otp":"1","newPassword":"NewPassword123"}`, app.ErrInvalidOTP, http.StatusBadRequest},
		{`{"identifier":"u@e.com","otp":"123456","newPassword":"123"}`, app.ErrPasswordTooShort, http.StatusBadRequest},
		{`{"identifier":"u@e.com","otp":"123456","newPassword":"NewPassword123"}`, errors.New("nhập sai quá nhiều lần, mã OTP đã bị vô hiệu hóa. Vui lòng lấy mã mới"), http.StatusTooManyRequests},
		{`{"identifier":"u@e.com","otp":"123456","newPassword":"NewPassword123"}`, errors.New("db"), http.StatusInternalServerError},
	}
	for _, c := range resetCases {
		rec := httptest.NewRecorder()
		newFullAuthMux(nil, nil, nil, &stubForgotUC{resetErr: c.err}, nil).ServeHTTP(
			rec,
			httptest.NewRequest(http.MethodPost, "/api/v1/auth/forgot-password/reset", strings.NewReader(c.body)),
		)
		if rec.Code != c.want {
			t.Fatalf("reset err=%v status=%d want=%d", c.err, rec.Code, c.want)
		}
	}
}

func TestVNeIDAndMe_Handlers(t *testing.T) {
	vneid := &stubVNeIDUC{}
	mux := newFullAuthMux(nil, nil, vneid, nil, nil)

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/auth/vneid/callback", strings.NewReader(`{"session_id":"s1","cccd_number":"012345678901"}`)))
	if rec.Code != http.StatusOK || vneid.gotInput.SessionID != "s1" {
		t.Fatalf("vneid callback status=%d input=%+v", rec.Code, vneid.gotInput)
	}

	rec = httptest.NewRecorder()
	newFullAuthMux(nil, nil, &stubVNeIDUC{}, nil, nil).ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/auth/vneid/callback", strings.NewReader(`{`)))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("vneid invalid json=%d want 400", rec.Code)
	}

	rec = httptest.NewRecorder()
	newFullAuthMux(nil, nil, &stubVNeIDUC{err: errors.New("redis down")}, nil, nil).ServeHTTP(
		rec, httptest.NewRequest(http.MethodPost, "/api/v1/auth/vneid/callback", strings.NewReader(`{"session_id":"s1","cccd_number":"012"}`)),
	)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("vneid err=%d want 500", rec.Code)
	}

	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/auth/vneid/sse", nil))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("vneid sse missing session_id=%d want 400", rec.Code)
	}

	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/auth/me", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("me unauth=%d want 401", rec.Code)
	}

	id := uuid.New()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/auth/me", nil)
	req.Header.Set("Authorization", "Bearer "+generateTestToken(sessionTestSecret, id, domain.RoleOrganizer, time.Minute))
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("me status=%d body=%s", rec.Code, rec.Body.String())
	}
	var me map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &me)
	if me["id"] != id.String() || me["role"] != string(domain.RoleOrganizer) {
		t.Fatalf("me body=%v", me)
	}
}
