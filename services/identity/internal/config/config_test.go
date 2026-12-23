package config_test

import (
	"testing"

	"github.com/eventflow/eventflow/libs/go/pii"
	"github.com/eventflow/eventflow/services/identity/internal/config"
)

func TestLoad_DevDungKhoaPIIMacDinhHopLe(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://x")
	t.Setenv("APP_ENV", "")
	t.Setenv("PII_ENC_KEY", "")
	t.Setenv("PII_HASH_KEY", "")
	c := config.Load()
	if !c.DevPIIKeys {
		t.Fatal("thieu khoa o dev phai danh dau DevPIIKeys")
	}
	if _, err := pii.NewProtector(c.PIIEncKey, c.PIIHashKey); err != nil {
		t.Fatalf("khoa dev phai hop le: %v", err)
	}
}

func TestLoad_ProductionBatBuocKhoa(t *testing.T) {
	for name, env := range map[string]map[string]string{
		"thieu khoa PII": {"JWT_SECRET": "s", "PII_ENC_KEY": "", "PII_HASH_KEY": ""},
		"thieu JWT":      {"JWT_SECRET": "", "PII_ENC_KEY": config.DevPIIEncKey, "PII_HASH_KEY": config.DevPIIHashKey},
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("DATABASE_URL", "postgres://x")
			t.Setenv("APP_ENV", "production")
			for k, v := range env {
				t.Setenv(k, v)
			}
			defer func() {
				if recover() == nil {
					t.Fatal("production thieu khoa phai dung khoi dong")
				}
			}()
			config.Load()
		})
	}
}

func TestLoad_SMSDefaultDisabled(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://x")
	t.Setenv("APP_ENV", "")
	t.Setenv("SMS_PROVIDER", "")
	t.Setenv("SMS_WEBHOOK_URL", "")
	t.Setenv("SMS_API_KEY", "")

	c := config.Load()
	if c.SMSWebhookEnabled() {
		t.Fatalf("expected SMS webhook disabled by default, got provider=%q url=%q", c.SMSProvider, c.SMSWebhookURL)
	}
}

func TestLoad_SMSExplicitNoneAndMock(t *testing.T) {
	for _, provider := range []string{"none", "mock", " MOCK "} {
		t.Run(provider, func(t *testing.T) {
			t.Setenv("DATABASE_URL", "postgres://x")
			t.Setenv("APP_ENV", "")
			t.Setenv("SMS_PROVIDER", provider)
			t.Setenv("SMS_WEBHOOK_URL", "https://sms.example.com/send")

			c := config.Load()
			if c.SMSWebhookEnabled() {
				t.Fatalf("expected SMS webhook disabled for provider %q", provider)
			}
		})
	}
}

func TestLoad_SMSWebhookConfigured(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://x")
	t.Setenv("APP_ENV", "")
	t.Setenv("SMS_PROVIDER", "webhook")
	t.Setenv("SMS_WEBHOOK_URL", "https://sms.example.com/send")
	t.Setenv("SMS_API_KEY", "secret-token")

	c := config.Load()
	if !c.SMSWebhookEnabled() {
		t.Fatal("expected SMS webhook enabled")
	}
	if c.SMSProvider != "webhook" || c.SMSWebhookURL != "https://sms.example.com/send" || c.SMSAPIKey != "secret-token" {
		t.Fatalf("unexpected SMS config: provider=%q url=%q apiKeySet=%v", c.SMSProvider, c.SMSWebhookURL, c.SMSAPIKey != "")
	}
}

func TestLoad_SMSAutoEnablesWebhookWhenURLSet(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://x")
	t.Setenv("APP_ENV", "")
	t.Setenv("SMS_PROVIDER", "")
	t.Setenv("SMS_WEBHOOK_URL", "http://sms.local/send")
	t.Setenv("SMS_API_KEY", "")

	c := config.Load()
	if c.SMSProvider != "webhook" || !c.SMSWebhookEnabled() {
		t.Fatalf("expected SMS auto-enabled as webhook, got provider=%q enabled=%v", c.SMSProvider, c.SMSWebhookEnabled())
	}
}

func TestLoad_SMSInvalidConfigPanics(t *testing.T) {
	cases := map[string]map[string]string{
		"webhook missing url":   {"SMS_PROVIDER": "webhook", "SMS_WEBHOOK_URL": ""},
		"webhook non-http url":  {"SMS_PROVIDER": "webhook", "SMS_WEBHOOK_URL": "ftp://bad.example.com/send"},
		"webhook malformed url": {"SMS_PROVIDER": "webhook", "SMS_WEBHOOK_URL": "not-a-url"},
		"unsupported provider":  {"SMS_PROVIDER": "twilio", "SMS_WEBHOOK_URL": "https://sms.example.com/send"},
	}
	for name, env := range cases {
		t.Run(name, func(t *testing.T) {
			t.Setenv("DATABASE_URL", "postgres://x")
			t.Setenv("APP_ENV", "")
			for k, v := range env {
				t.Setenv(k, v)
			}
			defer func() {
				if recover() == nil {
					t.Fatalf("expected panic for %s", name)
				}
			}()
			config.Load()
		})
	}
}
