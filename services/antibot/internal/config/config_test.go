package config

import (
	"strings"
	"testing"
	"time"

	"github.com/eventflow/eventflow/services/antibot/internal/domain"
)

func envOf(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

// Khong dat bien nao: gia tri mac dinh an toan cho moi truong dev, nguong khop domain.
func TestLoadFromEnv_MacDinh(t *testing.T) {
	cfg, err := LoadFromEnv(envOf(nil))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.HTTPAddr != ":8086" || cfg.RedisAddr != "localhost:6379" || cfg.DatabaseURL != "" {
		t.Fatalf("dia chi mac dinh sai: %+v", cfg)
	}
	if cfg.Mode != domain.ModeEnforce {
		t.Fatalf("mode = %q, muon enforce", cfg.Mode)
	}
	if !cfg.TurnstileMock || cfg.TurnstileSecret != "" {
		t.Fatalf("turnstile mac dinh phai mock: %+v", cfg)
	}
	if cfg.TurnstileURL != "https://challenges.cloudflare.com/turnstile/v0/siteverify" {
		t.Fatalf("TurnstileURL = %q", cfg.TurnstileURL)
	}
	if cfg.TurnstileTimeout != 1500*time.Millisecond {
		t.Fatalf("TurnstileTimeout = %v", cfg.TurnstileTimeout)
	}
	if cfg.Thresholds != domain.DefaultThresholds() {
		t.Fatalf("nguong mac dinh lech domain:\n got %+v\nwant %+v", cfg.Thresholds, domain.DefaultThresholds())
	}
}

func TestLoadFromEnv_DocBienMoiTruong(t *testing.T) {
	cfg, err := LoadFromEnv(envOf(map[string]string{
		"HTTP_ADDR":                     " :9000 ",
		"REDIS_ADDR":                    "redis:6379",
		"DATABASE_URL":                  "postgres://u@db/eventflow",
		"ANTIBOT_MODE":                  "  Shadow ",
		"TURNSTILE_SECRET":              "s3cret",
		"TURNSTILE_MOCK":                "FALSE",
		"TURNSTILE_VERIFY_URL":          "http://fake/siteverify",
		"ANTIBOT_R4_IDENTITY_THRESHOLD": " 8 ",
		"ANTIBOT_R6_CARD_THRESHOLD":     "1",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.HTTPAddr != ":9000" || cfg.RedisAddr != "redis:6379" || cfg.DatabaseURL != "postgres://u@db/eventflow" {
		t.Fatalf("dia chi: %+v", cfg)
	}
	if cfg.Mode != domain.ModeShadow {
		t.Fatalf("mode = %q, muon shadow (khong phan biet hoa thuong, bo khoang trang)", cfg.Mode)
	}
	if cfg.TurnstileMock || cfg.TurnstileSecret != "s3cret" || cfg.TurnstileURL != "http://fake/siteverify" {
		t.Fatalf("turnstile: %+v", cfg)
	}
	if cfg.Thresholds.R4IdentityThreshold != 8 || cfg.Thresholds.R6CardIdentityThreshold != 1 {
		t.Fatalf("nguong: %+v", cfg.Thresholds)
	}
}

// Chi dung chu "false" moi tat mock; gia tri la khac giu mock de khong vo tinh goi Cloudflare that.
func TestLoadFromEnv_TurnstileMockChiTatBangFalse(t *testing.T) {
	cases := map[string]bool{"": true, "true": true, "0": true, "no": true, "false": false, "False": false}
	for raw, want := range cases {
		cfg, err := LoadFromEnv(envOf(map[string]string{"TURNSTILE_MOCK": raw}))
		if err != nil || cfg.TurnstileMock != want {
			t.Fatalf("TURNSTILE_MOCK=%q: mock=%v err=%v, muon %v", raw, cfg.TurnstileMock, err, want)
		}
	}
}

func TestLoadFromEnv_ModeHopLe(t *testing.T) {
	for raw, want := range map[string]domain.Mode{
		"enforce": domain.ModeEnforce, "SHADOW": domain.ModeShadow, "off": domain.ModeOff, "   ": domain.ModeEnforce,
	} {
		cfg, err := LoadFromEnv(envOf(map[string]string{"ANTIBOT_MODE": raw}))
		if err != nil || cfg.Mode != want {
			t.Fatalf("ANTIBOT_MODE=%q: mode=%q err=%v, muon %q", raw, cfg.Mode, err, want)
		}
	}
}

// Cau hinh sai phai lam service khong khoi dong (fail-fast), khong duoc roi ve mac dinh im lang.
func TestLoadFromEnv_CauHinhSaiThiLoi(t *testing.T) {
	cases := []struct {
		name, key, val, wantInErr string
	}{
		{"mode la", "ANTIBOT_MODE", "block-all", "ANTIBOT_MODE"},
		{"R4 khong phai so", "ANTIBOT_R4_IDENTITY_THRESHOLD", "nam", "ANTIBOT_R4_IDENTITY_THRESHOLD"},
		{"R4 bang 0", "ANTIBOT_R4_IDENTITY_THRESHOLD", "0", "ANTIBOT_R4_IDENTITY_THRESHOLD"},
		{"R6 am", "ANTIBOT_R6_CARD_THRESHOLD", "-2", "ANTIBOT_R6_CARD_THRESHOLD"},
		{"R6 so thuc", "ANTIBOT_R6_CARD_THRESHOLD", "2.5", "ANTIBOT_R6_CARD_THRESHOLD"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := LoadFromEnv(envOf(map[string]string{tc.key: tc.val}))
			if err == nil || !strings.Contains(err.Error(), tc.wantInErr) {
				t.Fatalf("muon loi nhac %s, nhan %v", tc.wantInErr, err)
			}
		})
	}
}

// getenv == nil thi doc tu bien moi truong cua tien trinh.
func TestLoadFromEnv_NilDungOsGetenv(t *testing.T) {
	t.Setenv("ANTIBOT_MODE", "off")
	t.Setenv("HTTP_ADDR", ":7777")
	cfg, err := LoadFromEnv(nil)
	if err != nil || cfg.Mode != domain.ModeOff || cfg.HTTPAddr != ":7777" {
		t.Fatalf("cfg=%+v err=%v", cfg, err)
	}
}
