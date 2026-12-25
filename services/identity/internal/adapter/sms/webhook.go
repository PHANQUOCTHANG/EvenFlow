package sms

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/eventflow/eventflow/libs/go/httpx"
	"github.com/eventflow/eventflow/libs/go/otelx"
	"github.com/eventflow/eventflow/libs/go/pii"
	"github.com/eventflow/eventflow/services/identity/internal/domain"
)

// Purpose phan biet noi dung tin nhan OTP theo nghiep vu (dang ky / dat lai mat khau).
type Purpose string

const (
	PurposeDefault       Purpose = "default"
	PurposeRegister      Purpose = "register"
	PurposeResetPassword Purpose = "reset_password"
)

const (
	defaultHTTPTimeout = 5 * time.Second
	maxResponseDrain   = 4096
)

// WebhookNotifier gui OTP qua HTTP webhook cua nha cung cap SMS.
// Contract JSON khop voi services/notification/internal/adapter/sender/sms.go: {"to", "message"}.
type WebhookNotifier struct {
	EndpointURL string
	APIKey      string
	Client      *http.Client
}

var _ domain.OTPNotifier = (*WebhookNotifier)(nil)

type purposeNotifier struct {
	base    *WebhookNotifier
	purpose Purpose
}

var _ domain.OTPNotifier = (*purposeNotifier)(nil)

type smsPayload struct {
	To      string `json:"to"`
	Message string `json:"message"`
}

// NewWebhookNotifier tao adapter SMS webhook co timeout 5s va circuit breaker bao ve identity.
func NewWebhookNotifier(endpointURL, apiKey string) *WebhookNotifier {
	cb := httpx.NewCircuitBreaker(httpx.CircuitBreakerConfig{
		Name:                "sms_otp_webhook",
		FailureThreshold:    5,
		OpenTimeout:         15 * time.Second,
		HalfOpenMaxRequests: 2,
		OnStateChange: func(upstream string, _, to httpx.CircuitState) {
			otelx.RecordCircuitState("identity", upstream, to)
			if to == httpx.StateOpen {
				otelx.RecordCircuitTrip("identity", upstream)
			}
		},
	})
	return &WebhookNotifier{
		EndpointURL: strings.TrimSpace(endpointURL),
		APIKey:      strings.TrimSpace(apiKey),
		Client: &http.Client{
			Timeout:   defaultHTTPTimeout,
			Transport: httpx.NewCircuitBreakerTransport(http.DefaultTransport, cb),
		},
	}
}

// ForPurpose tra notifier dung chung client & circuit breaker voi thong diep theo muc dich.
func (s *WebhookNotifier) ForPurpose(purpose Purpose) domain.OTPNotifier {
	return &purposeNotifier{
		base:    s,
		purpose: purpose,
	}
}

// SendOTP gui ma OTP xac thuc qua webhook voi noi dung mac dinh.
func (s *WebhookNotifier) SendOTP(ctx context.Context, to string, otp string) error {
	return s.send(ctx, to, otp, PurposeDefault)
}

func (p *purposeNotifier) SendOTP(ctx context.Context, to string, otp string) error {
	return p.base.send(ctx, to, otp, p.purpose)
}

func (s *WebhookNotifier) send(ctx context.Context, to, otp string, purpose Purpose) error {
	endpoint := strings.TrimSpace(s.EndpointURL)
	if endpoint == "" {
		return errors.New("sms webhook endpoint URL is empty")
	}

	phone, ok := pii.NormalizePhoneVN(to)
	if !ok {
		return errors.New("invalid Vietnam phone number for SMS OTP")
	}

	code := strings.TrimSpace(otp)
	if code == "" {
		return errors.New("otp code is empty")
	}

	bodyBytes, err := json.Marshal(smsPayload{
		To:      phone,
		Message: formatOTPMessage(purpose, code),
	})
	if err != nil {
		return fmt.Errorf("marshal sms otp payload: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(bodyBytes))
	if err != nil {
		return errors.New("create sms otp http request failed")
	}
	req.Header.Set("Content-Type", "application/json")
	if s.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+s.APIKey)
	}

	client := s.Client
	if client == nil {
		client = &http.Client{Timeout: defaultHTTPTimeout}
	}

	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("dispatch sms otp request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxResponseDrain))

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("sms webhook returned non-2xx status: %d", resp.StatusCode)
	}

	return nil
}

func formatOTPMessage(purpose Purpose, otp string) string {
	switch purpose {
	case PurposeRegister:
		return fmt.Sprintf("EventFlow: Ma OTP dang ky tai khoan cua ban la %s. Co hieu luc trong 5 phut. Tuyet doi khong chia se ma nay cho bat ky ai.", otp)
	case PurposeResetPassword:
		return fmt.Sprintf("EventFlow: Ma OTP dat lai mat khau cua ban la %s. Co hieu luc trong 5 phut. Tuyet doi khong chia se ma nay cho bat ky ai.", otp)
	default:
		return fmt.Sprintf("EventFlow: Ma OTP xac thuc cua ban la %s. Co hieu luc trong 5 phut. Tuyet doi khong chia se ma nay cho bat ky ai.", otp)
	}
}
