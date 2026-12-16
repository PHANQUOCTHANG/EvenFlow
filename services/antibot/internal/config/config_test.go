package config

import (
	"testing"
	"time"

	"github.com/eventflow/eventflow/services/antibot/internal/domain"
)

func env(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

func TestLoadFromEnv_Defaults(t *testing.T) {
	cfg, err := LoadFromEnv(env(nil))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Mode != domain.ModeEnforce || cfg.HTTPAddr != ":8086" || cfg.RedisAddr != "localhost:6379" {
		t.Fatalf("defaults wrong: %+v", cfg)
	}
	if cfg.TurnstileURL != "https://challenges.cloudflare.com/turnstile/v0/siteverify" || cfg.TurnstileTimeout != 1500*time.Millisecond {
		t.Fatalf("turnstile defaults wrong: %+v", cfg)
	}
	if cfg.Thresholds != domain.DefaultThresholds() {
		t.Fatalf("thresholds must equal domain defaults, got %+v", cfg.Thresholds)
	}
	if !cfg.TurnstileMock {
		t.Fatal("turnstile mock defaults to true unless TURNSTILE_MOCK=false")
	}
}

func TestLoadFromEnv_OverridesAndModeNormalisation(t *testing.T) {
	cfg, err := LoadFromEnv(env(map[string]string{
		"ANTIBOT_MODE":                  "  SHADOW ",
		"ANTIBOT_R4_IDENTITY_THRESHOLD": "8",
		"ANTIBOT_R6_CARD_THRESHOLD":     " 2 ",
		"HTTP_ADDR":                     " :9000 ",
		"REDIS_ADDR":                    "redis:6379",
		"DATABASE_URL":                  "postgres://x",
		"TURNSTILE_SECRET":              "sec",
		"TURNSTILE_MOCK":                "FALSE",
		"TURNSTILE_VERIFY_URL":          "http://cf.local/verify",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Mode != domain.ModeShadow || cfg.Thresholds.R4IdentityThreshold != 8 || cfg.Thresholds.R6CardIdentityThreshold != 2 {
		t.Fatalf("%+v", cfg)
	}
	if cfg.HTTPAddr != ":9000" || cfg.RedisAddr != "redis:6379" || cfg.DatabaseURL != "postgres://x" ||
		cfg.TurnstileSecret != "sec" || cfg.TurnstileMock || cfg.TurnstileURL != "http://cf.local/verify" {
		t.Fatalf("%+v", cfg)
	}
}

func TestLoadFromEnv_ValidModes(t *testing.T) {
	for _, m := range []domain.Mode{domain.ModeEnforce, domain.ModeShadow, domain.ModeOff} {
		cfg, err := LoadFromEnv(env(map[string]string{"ANTIBOT_MODE": string(m)}))
		if err != nil || cfg.Mode != m {
			t.Errorf("mode %s: cfg=%v err=%v", m, cfg.Mode, err)
		}
	}
}

func TestLoadFromEnv_FailFastOnBadValues(t *testing.T) {
	cases := map[string]map[string]string{
		"unknown mode":  {"ANTIBOT_MODE": "monitor"},
		"r4 not number": {"ANTIBOT_R4_IDENTITY_THRESHOLD": "abc"},
		"r4 zero":       {"ANTIBOT_R4_IDENTITY_THRESHOLD": "0"},
		"r6 negative":   {"ANTIBOT_R6_CARD_THRESHOLD": "-1"},
		"r6 not number": {"ANTIBOT_R6_CARD_THRESHOLD": "x"},
	}
	for name, m := range cases {
		if _, err := LoadFromEnv(env(m)); err == nil {
			t.Errorf("%s: expected error", name)
		}
	}
}

func TestLoadFromEnv_NilGetenvUsesOSEnv(t *testing.T) {
	t.Setenv("ANTIBOT_MODE", "off")
	cfg, err := LoadFromEnv(nil)
	if err != nil || cfg.Mode != domain.ModeOff {
		t.Fatalf("cfg=%v err=%v", cfg.Mode, err)
	}
}
