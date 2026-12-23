package sms

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/eventflow/eventflow/libs/go/httpx"
)

func TestWebhookNotifier_SendOTP_SuccessAndNormalization(t *testing.T) {
	ctx := context.Background()
	var (
		mu             sync.Mutex
		gotMethod      string
		gotContentType string
		gotAuth        string
		gotPayload     smsPayload
	)

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload smsPayload
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Errorf("decode payload: %v", err)
		}
		mu.Lock()
		gotMethod = r.Method
		gotContentType = r.Header.Get("Content-Type")
		gotAuth = r.Header.Get("Authorization")
		gotPayload = payload
		mu.Unlock()
		w.WriteHeader(http.StatusAccepted)
	}))
	defer ts.Close()

	n := NewWebhookNotifier(ts.URL, "secret-key")
	for _, rawPhone := range []string{"0987654321", "+84 987 654 321"} {
		if err := n.SendOTP(ctx, rawPhone, "654321"); err != nil {
			t.Fatalf("unexpected error for %q: %v", rawPhone, err)
		}
		mu.Lock()
		method, contentType, auth, payload := gotMethod, gotContentType, gotAuth, gotPayload
		mu.Unlock()
		if method != http.MethodPost {
			t.Fatalf("method = %q, want POST", method)
		}
		if contentType != "application/json" {
			t.Fatalf("content-type = %q, want application/json", contentType)
		}
		if auth != "Bearer secret-key" {
			t.Fatalf("authorization = %q, want Bearer secret-key", auth)
		}
		if payload.To != "84987654321" {
			t.Fatalf("payload.to = %q, want 84987654321", payload.To)
		}
		if !strings.Contains(payload.Message, "654321") {
			t.Fatalf("payload.message missing OTP: %q", payload.Message)
		}
	}
}

func TestWebhookNotifier_ForPurpose_MessagesAndSharedBreaker(t *testing.T) {
	var (
		hits        atomic.Int32
		failMode    atomic.Bool
		lastMessage atomic.Value
	)
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		var p smsPayload
		if err := json.NewDecoder(r.Body).Decode(&p); err == nil {
			lastMessage.Store(p.Message)
		}
		if failMode.Load() {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer ts.Close()

	base := NewWebhookNotifier(ts.URL, "k")
	regNotifier := base.ForPurpose(PurposeRegister)
	resetNotifier := base.ForPurpose(PurposeResetPassword)

	if err := regNotifier.SendOTP(context.Background(), "0912345678", "111222"); err != nil {
		t.Fatalf("register SendOTP failed: %v", err)
	}
	if msg, _ := lastMessage.Load().(string); !strings.Contains(msg, "dang ky") || !strings.Contains(msg, "111222") {
		t.Fatalf("unexpected register message: %q", msg)
	}

	if err := resetNotifier.SendOTP(context.Background(), "0912345678", "333444"); err != nil {
		t.Fatalf("reset SendOTP failed: %v", err)
	}
	if msg, _ := lastMessage.Load().(string); !strings.Contains(msg, "dat lai mat khau") || !strings.Contains(msg, "333444") {
		t.Fatalf("unexpected reset message: %q", msg)
	}

	hits.Store(0)
	failMode.Store(true)
	for range 3 {
		if err := regNotifier.SendOTP(context.Background(), "0912345678", "111222"); err == nil {
			t.Fatal("expected error from register notifier on 500")
		}
	}
	for range 2 {
		if err := resetNotifier.SendOTP(context.Background(), "0912345678", "333444"); err == nil {
			t.Fatal("expected error from reset notifier on 500")
		}
	}
	if hits.Load() != 5 {
		t.Fatalf("hits = %d, want 5", hits.Load())
	}

	err := regNotifier.SendOTP(context.Background(), "0912345678", "555666")
	if !errors.Is(err, httpx.ErrCircuitOpen) {
		t.Fatalf("expected ErrCircuitOpen from shared breaker, got %v", err)
	}
	if hits.Load() != 5 {
		t.Fatalf("open breaker still called webhook: hits=%d", hits.Load())
	}
}

func TestWebhookNotifier_NoAuthHeaderWhenAPIKeyEmpty(t *testing.T) {
	var (
		mu         sync.Mutex
		authHeader string
	)
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		authHeader = r.Header.Get("Authorization")
		mu.Unlock()
		w.WriteHeader(http.StatusOK)
	}))
	defer ts.Close()

	n := NewWebhookNotifier(ts.URL, "")
	if err := n.SendOTP(context.Background(), "0912345678", "123456"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	mu.Lock()
	gotAuth := authHeader
	mu.Unlock()
	if gotAuth != "" {
		t.Fatalf("expected empty Authorization header, got %q", gotAuth)
	}
}

func TestWebhookNotifier_ValidationRejectsWithoutHTTPCall(t *testing.T) {
	var hits atomic.Int32
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer ts.Close()

	n := NewWebhookNotifier(ts.URL, "super-secret-api-key")
	for _, tc := range []struct {
		name string
		n    *WebhookNotifier
		to   string
		otp  string
	}{
		{"invalid text phone", n, "invalid", "123456"},
		{"invalid prefix phone", n, "0123456789", "123456"},
		{"empty otp", n, "0912345678", "   "},
		{"empty endpoint", NewWebhookNotifier("", "super-secret-api-key"), "0912345678", "123456"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.n.SendOTP(context.Background(), tc.to, tc.otp)
			if err == nil {
				t.Fatal("expected validation error")
			}
			errStr := err.Error()
			for _, forbidden := range []string{"0123456789", "0912345678", "123456", "super-secret-api-key"} {
				if strings.Contains(errStr, forbidden) {
					t.Fatalf("error leaked sensitive value %q: %s", forbidden, errStr)
				}
			}
		})
	}
	if hits.Load() != 0 {
		t.Fatalf("expected 0 HTTP calls on validation failures, got %d", hits.Load())
	}
}

func TestWebhookNotifier_Non2xxReturnsErrorWithoutLeakingSecrets(t *testing.T) {
	for _, status := range []int{http.StatusUnauthorized, http.StatusInternalServerError} {
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(status)
			_, _ = w.Write([]byte("echo 0987654321 otp=654321 key=super-secret-key"))
		}))
		n := NewWebhookNotifier(ts.URL, "super-secret-key")
		err := n.SendOTP(context.Background(), "0987654321", "654321")
		ts.Close()
		if err == nil {
			t.Fatalf("expected error on status %d", status)
		}
		errStr := err.Error()
		if !strings.Contains(errStr, http.StatusText(status)) && !strings.Contains(errStr, "non-2xx status:") {
			t.Fatalf("expected status error message, got %q", errStr)
		}
		for _, secret := range []string{"0987654321", "84987654321", "654321", "super-secret-key"} {
			if strings.Contains(errStr, secret) {
				t.Fatalf("error leaked secret %q: %s", secret, errStr)
			}
		}
	}
}

func TestWebhookNotifier_CircuitBreakerTripsOnRepeated500(t *testing.T) {
	var hits atomic.Int32
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer ts.Close()

	n := NewWebhookNotifier(ts.URL, "secret-token")
	for range 5 {
		if err := n.SendOTP(context.Background(), "0987654321", "123456"); err == nil {
			t.Fatal("expected error on 500")
		}
	}
	if hits.Load() != 5 {
		t.Fatalf("hits = %d, want 5", hits.Load())
	}

	err := n.SendOTP(context.Background(), "0987654321", "123456")
	if !errors.Is(err, httpx.ErrCircuitOpen) {
		t.Fatalf("expected ErrCircuitOpen, got %v", err)
	}
	if hits.Load() != 5 {
		t.Fatalf("open circuit called webhook again: hits=%d", hits.Load())
	}
}
