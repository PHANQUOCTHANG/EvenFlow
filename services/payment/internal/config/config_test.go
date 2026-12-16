package config_test

import (
	"reflect"
	"testing"

	"github.com/eventflow/eventflow/services/payment/internal/config"
)

var envKeys = []string{
	"HTTP_ADDR", "DATABASE_URL", "PAYMENT_DEFAULT_PROVIDER", "PAYMENT_ENABLED_PROVIDERS", "PAYMENT_SANDBOX_MODE",
	"VNPAY_TMN_CODE", "VNPAY_HASH_SECRET", "VNPAY_BASE_URL", "VNPAY_RETURN_URL",
	"MOMO_PARTNER_CODE", "MOMO_ACCESS_KEY", "MOMO_SECRET_KEY", "MOMO_ENDPOINT", "MOMO_RETURN_URL", "MOMO_NOTIFY_URL",
	"STRIPE_PUBLISHABLE_KEY", "STRIPE_SECRET_KEY", "STRIPE_WEBHOOK_SECRET", "STRIPE_SUCCESS_URL", "STRIPE_CANCEL_URL",
}

func clearEnv(t *testing.T) {
	t.Helper()
	for _, k := range envKeys {
		t.Setenv(k, "")
	}
}

func TestLoadFromEnv_Defaults(t *testing.T) {
	clearEnv(t)
	c := config.LoadFromEnv()
	if c.HTTPAddr != ":8085" || c.DefaultProvider != "sandbox" || c.SandboxMode != "success" {
		t.Errorf("mac dinh sai: %+v", c)
	}
	if c.DatabaseURL != "postgres://eventflow:eventflow@localhost:5432/eventflow?sslmode=disable" {
		t.Errorf("DatabaseURL mac dinh sai: %q", c.DatabaseURL)
	}
	if want := []string{"sandbox", "vnpay", "momo", "stripe"}; !reflect.DeepEqual(c.EnabledProviders, want) {
		t.Errorf("EnabledProviders = %v, mong %v", c.EnabledProviders, want)
	}
	if c.VNPayTmnCode != "EVENTFLOW_SANDBOX" || c.MoMoPartnerCode != "MOMO_EVENTFLOW" || c.StripePublishableKey != "pk_test_eventflow" ||
		c.StripeSecretKey != "sk_test_eventflow" || c.VNPayBaseURL == "" || c.MoMoEndpoint == "" {
		t.Errorf("gia tri mac dinh cua provider sai: %+v", c)
	}
	// Khong co mac dinh cho callback URL va webhook secret (khong duoc dung secret mac dinh).
	if c.VNPayReturnURL != "" || c.MoMoReturnURL != "" || c.MoMoNotifyURL != "" || c.StripeWebhookSecret != "" ||
		c.StripeSuccessURL != "" || c.StripeCancelURL != "" {
		t.Errorf("URL/secret khong duoc co mac dinh: %+v", c)
	}
}

func TestLoadFromEnv_Overrides_NormalizeProviders(t *testing.T) {
	clearEnv(t)
	t.Setenv("HTTP_ADDR", ":9999")
	t.Setenv("DATABASE_URL", "postgres://x")
	t.Setenv("PAYMENT_DEFAULT_PROVIDER", "  VNPay ")
	t.Setenv("PAYMENT_ENABLED_PROVIDERS", " VNPay, ,Stripe,, ")
	t.Setenv("PAYMENT_SANDBOX_MODE", " FAIL ")
	t.Setenv("VNPAY_TMN_CODE", "tmn")
	t.Setenv("VNPAY_HASH_SECRET", "hs")
	t.Setenv("VNPAY_RETURN_URL", "https://r")
	t.Setenv("MOMO_NOTIFY_URL", "https://n")
	t.Setenv("STRIPE_WEBHOOK_SECRET", "whsec")
	c := config.LoadFromEnv()
	if c.HTTPAddr != ":9999" || c.DatabaseURL != "postgres://x" || c.DefaultProvider != "vnpay" || c.SandboxMode != "fail" {
		t.Errorf("override sai: %+v", c)
	}
	if want := []string{"vnpay", "stripe"}; !reflect.DeepEqual(c.EnabledProviders, want) {
		t.Errorf("EnabledProviders = %v, mong %v", c.EnabledProviders, want)
	}
	if c.VNPayTmnCode != "tmn" || c.VNPayHashSecret != "hs" || c.VNPayReturnURL != "https://r" || c.MoMoNotifyURL != "https://n" || c.StripeWebhookSecret != "whsec" {
		t.Errorf("override provider sai: %+v", c)
	}
}

// Danh sach chi gom dau phay/khoang trang => quay ve mac dinh thay vi khong bat provider nao.
func TestLoadFromEnv_BlankProviderList_FallsBackToDefault(t *testing.T) {
	clearEnv(t)
	t.Setenv("PAYMENT_ENABLED_PROVIDERS", " , ,")
	if got := config.LoadFromEnv().EnabledProviders; len(got) != 4 {
		t.Errorf("EnabledProviders = %v, mong 4 provider mac dinh", got)
	}
}
