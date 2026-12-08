package config_test

import (
	"testing"
	"time"

	"github.com/eventflow/eventflow/services/gateway/internal/config"
)

func TestLoad_MacDinhChoDev(t *testing.T) {
	t.Setenv("JWT_SECRET", "")
	t.Setenv("APP_ENV", "")
	c, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if !c.DevSecret || c.JWTSecret != config.DevJWTSecret {
		t.Fatal("thieu JWT_SECRET o dev phai dung secret mac dinh va danh dau DevSecret")
	}
	if c.HTTPAddr != ":8080" || c.Upstreams[config.Identity].String() != "http://localhost:8083" {
		t.Fatalf("mac dinh sai: %s %s", c.HTTPAddr, c.Upstreams[config.Identity])
	}
	if r := c.Rates[config.RateQueuePoll]; r.PerSecond != 0.5 || r.Burst != 3 {
		t.Fatalf("rate queue_poll mac dinh sai: %+v", r)
	}
}

func TestLoad_ProductionBatBuocJWTSecret(t *testing.T) {
	t.Setenv("JWT_SECRET", "")
	t.Setenv("APP_ENV", "production")
	if _, err := config.Load(); err == nil {
		t.Fatal("production thieu JWT_SECRET phai loi")
	}
}

func TestLoad_DocBienMoiTruong(t *testing.T) {
	t.Setenv("JWT_SECRET", "s")
	t.Setenv("EVENT_URL", "http://event:8084")
	t.Setenv("CORS_ALLOWED_ORIGINS", "https://a.example, https://b.example")
	t.Setenv("RATE_DEFAULT", "50:100")
	c, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if c.Upstreams[config.Event].Host != "event:8084" {
		t.Fatalf("EVENT_URL = %s", c.Upstreams[config.Event])
	}
	if len(c.AllowedOrigins) != 2 || c.AllowedOrigins[1] != "https://b.example" {
		t.Fatalf("origins = %v", c.AllowedOrigins)
	}
	if r := c.Rates[config.RateDefault]; r.PerSecond != 50 || r.Burst != 100 {
		t.Fatalf("RATE_DEFAULT = %+v", r)
	}
}

func TestLoad_TuChoiCauHinhHong(t *testing.T) {
	for k, v := range map[string]string{
		"TICKETING_URL":            "khong-phai-url",
		"RATE_QUEUE_POLL":          "nhanh",
		"RATE_AUTH":                "0:5",
		"RATE_DEFAULT":             "5:0",
		"SHED_ENABLED":             "maybe",
		"SHED_MAX_INFLIGHT":        "0",
		"SHED_LOW_RATIO":           "0",
		"SHED_NORMAL_RATIO":        "1.5",
		"SHED_OVERLOAD_LATENCY":    "-1s",
		"SHED_RETRY_AFTER_SECONDS": "0",
		"CB_ENABLED":               "notabool",
		"CB_FAILURE_THRESHOLD":     "0",
		"CB_OPEN_TIMEOUT":          "0s",
		"CB_HALF_OPEN_MAX":         "-1",
	} {
		t.Run(k, func(t *testing.T) {
			t.Setenv(k, v)
			if _, err := config.Load(); err == nil {
				t.Fatalf("%s=%q phai loi", k, v)
			}
		})
	}
}

func TestLoad_ResilienceDefaultsAndOverrides(t *testing.T) {
	t.Setenv("JWT_SECRET", "s")
	c, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if !c.Shed.Enabled || c.Shed.MaxInFlight != 2000 || c.Shed.LowRatio != 0.50 || c.Shed.NormalRatio != 0.75 || c.Shed.HighRatio != 0.95 {
		t.Fatalf("unexpected shed defaults: %+v", c.Shed)
	}
	if !c.CircuitBreaker.Enabled || c.CircuitBreaker.FailureThreshold != 5 || c.CircuitBreaker.OpenTimeout != 10*time.Second || c.CircuitBreaker.HalfOpenMaxRequests != 2 {
		t.Fatalf("unexpected cb defaults: %+v", c.CircuitBreaker)
	}

	t.Setenv("SHED_MAX_INFLIGHT", "500")
	t.Setenv("SHED_LOW_RATIO", "0.4")
	t.Setenv("SHED_NORMAL_RATIO", "0.7")
	t.Setenv("SHED_HIGH_RATIO", "0.9")
	t.Setenv("SHED_OVERLOAD_LATENCY", "250ms")
	t.Setenv("SHED_RETRY_AFTER_SECONDS", "5")
	t.Setenv("CB_FAILURE_THRESHOLD", "3")
	t.Setenv("CB_OPEN_TIMEOUT", "15s")
	t.Setenv("CB_HALF_OPEN_MAX", "4")
	c2, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if c2.Shed.MaxInFlight != 500 || c2.Shed.OverloadLatency != 250*time.Millisecond || c2.Shed.RetryAfterSeconds != 5 {
		t.Fatalf("unexpected shed overrides: %+v", c2.Shed)
	}
	if c2.CircuitBreaker.FailureThreshold != 3 || c2.CircuitBreaker.OpenTimeout != 15*time.Second || c2.CircuitBreaker.HalfOpenMaxRequests != 4 {
		t.Fatalf("unexpected cb overrides: %+v", c2.CircuitBreaker)
	}

	t.Setenv("SHED_LOW_RATIO", "0.8")
	t.Setenv("SHED_NORMAL_RATIO", "0.6")
	if _, err := config.Load(); err == nil {
		t.Fatal("expected error when low ratio > normal ratio")
	}
}
