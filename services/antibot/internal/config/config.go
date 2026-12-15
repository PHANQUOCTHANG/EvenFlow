package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/eventflow/eventflow/services/antibot/internal/domain"
)

// Config chua toan bo cau hinh cua antibot-svc, validate fail-fast luc khoi dong.
type Config struct {
	HTTPAddr        string
	RedisAddr       string
	DatabaseURL     string
	Mode            domain.Mode
	TurnstileSecret string
	TurnstileMock   bool
	TurnstileURL    string
	TurnstileTimeout time.Duration
	Thresholds      domain.Thresholds
}

func LoadFromEnv(getenv func(string) string) (Config, error) {
	if getenv == nil {
		getenv = os.Getenv
	}
	mode := domain.Mode(strings.ToLower(strings.TrimSpace(getenv("ANTIBOT_MODE"))))
	if mode == "" {
		mode = domain.ModeEnforce
	}
	switch mode {
	case domain.ModeEnforce, domain.ModeShadow, domain.ModeOff:
	default:
		return Config{}, fmt.Errorf("ANTIBOT_MODE=%q khong hop le (enforce|shadow|off)", mode)
	}

	r4, err := intEnv(getenv, "ANTIBOT_R4_IDENTITY_THRESHOLD", 5)
	if err != nil {
		return Config{}, err
	}
	r6, err := intEnv(getenv, "ANTIBOT_R6_CARD_THRESHOLD", 3)
	if err != nil {
		return Config{}, err
	}

	turnstileMock := strings.ToLower(getenv("TURNSTILE_MOCK")) != "false"
	turnstileURL := getenv("TURNSTILE_VERIFY_URL")
	if turnstileURL == "" {
		turnstileURL = "https://challenges.cloudflare.com/turnstile/v0/siteverify"
	}

	return Config{
		HTTPAddr:         strEnv(getenv, "HTTP_ADDR", ":8086"),
		RedisAddr:        strEnv(getenv, "REDIS_ADDR", "localhost:6379"),
		DatabaseURL:      getenv("DATABASE_URL"),
		Mode:             mode,
		TurnstileSecret:  getenv("TURNSTILE_SECRET"),
		TurnstileMock:    turnstileMock,
		TurnstileURL:     turnstileURL,
		TurnstileTimeout: 1500 * time.Millisecond,
		Thresholds: domain.Thresholds{
			RenderToClickMinMs:       120,
			RequestVarianceMaxMs:     15,
			RequestMeanMaxMs:         2000,
			R4IdentityThreshold:      r4,
			R6CardIdentityThreshold:  r6,
			R7SeatRepeatThreshold:    2,
			ChallengeScoreMin:        0.30,
			SlowLaneScoreMin:         0.60,
			BlockScoreMin:            0.85,
		},
	}, nil
}

func strEnv(getenv func(string) string, k, def string) string {
	if v := strings.TrimSpace(getenv(k)); v != "" {
		return v
	}
	return def
}

func intEnv(getenv func(string) string, k string, def int) (int, error) {
	raw := strings.TrimSpace(getenv(k))
	if raw == "" {
		return def, nil
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 1 {
		return 0, fmt.Errorf("%s=%q phai la so nguyen >= 1", k, raw)
	}
	return n, nil
}
