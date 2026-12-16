package config_test

import (
	"testing"

	"github.com/eventflow/eventflow/services/notification/internal/config"
)

var allKeys = []string{"HTTP_ADDR", "EMAIL_PROVIDER", "SMTP_HOST", "SMTP_PORT", "SMTP_USER", "SMTP_PASSWORD",
	"SMTP_FROM", "SMS_PROVIDER", "SMS_WEBHOOK_URL", "SMS_API_KEY", "AMQP_URL", "DATABASE_URL"}

func clearEnv(t *testing.T) {
	t.Helper()
	for _, k := range allKeys {
		t.Setenv(k, "") // rong = chua dat (getEnv coi rong la mac dinh)
	}
}

func TestLoadFromEnv_MacDinh(t *testing.T) {
	clearEnv(t)
	got := config.LoadFromEnv()
	want := config.Config{
		HTTPAddr: ":8087", EmailProvider: "mock", SMTPHost: "localhost", SMTPPort: 587,
		SMTPFrom: "no-reply@evenflow.vn", SMSProvider: "mock", AMQPURL: "amqp://guest:guest@localhost:5672/",
	}
	if got != want {
		t.Fatalf("mac dinh sai:\n got %+v\nwant %+v", got, want)
	}
}

func TestLoadFromEnv_DocBienMoiTruong(t *testing.T) {
	clearEnv(t)
	env := map[string]string{
		"HTTP_ADDR": ":9999", "EMAIL_PROVIDER": "smtp", "SMTP_HOST": "mail.example.com", "SMTP_PORT": "2525",
		"SMTP_USER": "u", "SMTP_PASSWORD": "p", "SMTP_FROM": "ops@example.com", "SMS_PROVIDER": "webhook",
		"SMS_WEBHOOK_URL": "https://sms.example.com/send", "SMS_API_KEY": "k", "AMQP_URL": "amqp://x:y@rabbit:5672/",
		"DATABASE_URL": "postgres://db/eventflow",
	}
	for k, v := range env {
		t.Setenv(k, v)
	}
	got := config.LoadFromEnv()
	want := config.Config{
		HTTPAddr: ":9999", EmailProvider: "smtp", SMTPHost: "mail.example.com", SMTPPort: 2525, SMTPUser: "u",
		SMTPPassword: "p", SMTPFrom: "ops@example.com", SMSProvider: "webhook", SMSWebhookURL: "https://sms.example.com/send",
		SMSAPIKey: "k", AMQPURL: "amqp://x:y@rabbit:5672/", DatabaseURL: "postgres://db/eventflow",
	}
	if got != want {
		t.Fatalf("\n got %+v\nwant %+v", got, want)
	}
}

// SMTP_PORT khong phai so thi roi ve mac dinh thay vi lam sap khoi dong.
func TestLoadFromEnv_PortKhongPhaiSoDungMacDinh(t *testing.T) {
	clearEnv(t)
	t.Setenv("SMTP_PORT", "abc")
	if got := config.LoadFromEnv().SMTPPort; got != 587 {
		t.Fatalf("SMTPPort = %d, muon 587", got)
	}
}
