// Package config doc cau hinh gateway tu bien moi truong.
package config

import (
	"fmt"
	"net/netip"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/eventflow/eventflow/services/gateway/internal/clientip"
)

// DevJWTSecret trung gia tri mac dinh cua identity de local chay duoc khong can .env.
const DevJWTSecret = "development-secret"

// Rate la toc do (request/giay) va so request dot bien cho phep cua mot lop route.
type Rate struct {
	PerSecond float64
	Burst     int
}

// ShedConfig cau hinh load shedding co phan lop uu tien tai gateway.
type ShedConfig struct {
	Enabled           bool
	MaxInFlight       int
	LowRatio          float64
	NormalRatio       float64
	HighRatio         float64
	OverloadLatency   time.Duration
	RetryAfterSeconds int
}

// CircuitBreakerConfig cau hinh ngat mach theo tung upstream tai gateway.
type CircuitBreakerConfig struct {
	Enabled             bool
	FailureThreshold    int
	OpenTimeout         time.Duration
	HalfOpenMaxRequests int
}

// Config cua gateway.
type Config struct {
	HTTPAddr       string
	JWTSecret      string
	DevSecret      bool // dang dung DevJWTSecret: chi chap nhan khi APP_ENV khong phai production
	Upstreams      map[string]*url.URL
	AllowedOrigins []string
	Rates          map[string]Rate
	MaxBodyBytes   int64
	// TrustedProxies: chi tin X-Forwarded-For khi ket noi truc tiep den tu cac dai nay
	// (TRUSTED_PROXY_CIDRS). Rong = khong bao gio tin.
	TrustedProxies []netip.Prefix
	Shed           ShedConfig
	CircuitBreaker CircuitBreakerConfig
}

// Ten upstream dung trong bang route.
const (
	Identity    = "identity"
	Event       = "event"
	Waitingroom = "waitingroom"
	Ticketing   = "ticketing"
	Payment     = "payment"
	Assistant   = "assistant"
	Antibot     = "antibot"
)

var upstreamDefaults = map[string][2]string{
	Identity:    {"IDENTITY_URL", "http://localhost:8083"},
	Event:       {"EVENT_URL", "http://localhost:8084"},
	Waitingroom: {"WAITINGROOM_URL", "http://localhost:8081"},
	Ticketing:   {"TICKETING_URL", "http://localhost:8082"},
	Payment:     {"PAYMENT_URL", "http://localhost:8085"},
	Assistant:   {"ASSISTANT_URL", "http://localhost:8090"},
	Antibot:     {"ANTIBOT_URL", "http://localhost:8086"},
}

// Lop gioi han toc do (xem proxy.Routes).
const (
	RateAuth      = "auth"       // dang nhap, OTP, refresh: theo IP, chong do mat khau
	RateQueuePoll = "queue_poll" // GET queue/status: theo nguoi, chan poll day hon poll_after_ms (BR-Q4)
	RateDefault   = "default"    // con lai: theo nguoi neu da dang nhap, nguoc lai theo IP
)

var rateDefaults = map[string]Rate{
	RateAuth:      {PerSecond: 1, Burst: 10},
	RateQueuePoll: {PerSecond: 0.5, Burst: 3},
	RateDefault:   {PerSecond: 10, Burst: 30},
}

// Load doc cau hinh. Loi khi URL upstream hong, rate sai cu phap, TRUSTED_PROXY_CIDRS hong,
// hoac production ma thieu JWT_SECRET.
func Load() (*Config, error) {
	c := &Config{
		HTTPAddr:     getenv("HTTP_ADDR", ":8080"),
		JWTSecret:    os.Getenv("JWT_SECRET"),
		Upstreams:    map[string]*url.URL{},
		Rates:        map[string]Rate{},
		MaxBodyBytes: 1 << 20,
	}
	if c.JWTSecret == "" {
		if strings.EqualFold(os.Getenv("APP_ENV"), "production") {
			return nil, fmt.Errorf("JWT_SECRET bat buoc khi APP_ENV=production")
		}
		c.JWTSecret, c.DevSecret = DevJWTSecret, true
	}

	for name, d := range upstreamDefaults {
		raw := getenv(d[0], d[1])
		u, err := url.Parse(raw)
		if err != nil || u.Scheme == "" || u.Host == "" {
			return nil, fmt.Errorf("%s=%q khong phai URL hop le", d[0], raw)
		}
		c.Upstreams[name] = u
	}

	for _, o := range strings.Split(getenv("CORS_ALLOWED_ORIGINS", "http://localhost:3000"), ",") {
		if o = strings.TrimSpace(o); o != "" {
			c.AllowedOrigins = append(c.AllowedOrigins, o)
		}
	}

	for class, d := range rateDefaults {
		key := "RATE_" + strings.ToUpper(class)
		r, err := parseRate(os.Getenv(key), d)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", key, err)
		}
		c.Rates[class] = r
	}

	trusted, err := clientip.ParseTrusted(os.Getenv("TRUSTED_PROXY_CIDRS"))
	if err != nil {
		return nil, fmt.Errorf("TRUSTED_PROXY_CIDRS: %w", err)
	}
	c.TrustedProxies = trusted

	shedCfg, err := loadShedConfig()
	if err != nil {
		return nil, err
	}
	c.Shed = shedCfg

	cbCfg, err := loadCircuitBreakerConfig()
	if err != nil {
		return nil, err
	}
	c.CircuitBreaker = cbCfg

	return c, nil
}

func loadShedConfig() (ShedConfig, error) {
	enabled, err := parseBoolEnv("SHED_ENABLED", true)
	if err != nil {
		return ShedConfig{}, err
	}
	maxInFlight, err := parsePositiveIntEnv("SHED_MAX_INFLIGHT", 2000)
	if err != nil {
		return ShedConfig{}, err
	}
	lowRatio, err := parseRatioEnv("SHED_LOW_RATIO", 0.50)
	if err != nil {
		return ShedConfig{}, err
	}
	normalRatio, err := parseRatioEnv("SHED_NORMAL_RATIO", 0.75)
	if err != nil {
		return ShedConfig{}, err
	}
	highRatio, err := parseRatioEnv("SHED_HIGH_RATIO", 0.95)
	if err != nil {
		return ShedConfig{}, err
	}
	if lowRatio > normalRatio || normalRatio > highRatio {
		return ShedConfig{}, fmt.Errorf("SHED_*_RATIO phai thoa man low <= normal <= high (nhan %.2f, %.2f, %.2f)", lowRatio, normalRatio, highRatio)
	}
	overloadLatency, err := parseNonNegDurationEnv("SHED_OVERLOAD_LATENCY", time.Second)
	if err != nil {
		return ShedConfig{}, err
	}
	retryAfter, err := parsePositiveIntEnv("SHED_RETRY_AFTER_SECONDS", 2)
	if err != nil {
		return ShedConfig{}, err
	}
	return ShedConfig{
		Enabled:           enabled,
		MaxInFlight:       maxInFlight,
		LowRatio:          lowRatio,
		NormalRatio:       normalRatio,
		HighRatio:         highRatio,
		OverloadLatency:   overloadLatency,
		RetryAfterSeconds: retryAfter,
	}, nil
}

func loadCircuitBreakerConfig() (CircuitBreakerConfig, error) {
	enabled, err := parseBoolEnv("CB_ENABLED", true)
	if err != nil {
		return CircuitBreakerConfig{}, err
	}
	failureThreshold, err := parsePositiveIntEnv("CB_FAILURE_THRESHOLD", 5)
	if err != nil {
		return CircuitBreakerConfig{}, err
	}
	openTimeout, err := parsePositiveDurationEnv("CB_OPEN_TIMEOUT", 10*time.Second)
	if err != nil {
		return CircuitBreakerConfig{}, err
	}
	halfOpenMax, err := parsePositiveIntEnv("CB_HALF_OPEN_MAX", 2)
	if err != nil {
		return CircuitBreakerConfig{}, err
	}
	return CircuitBreakerConfig{
		Enabled:             enabled,
		FailureThreshold:    failureThreshold,
		OpenTimeout:         openTimeout,
		HalfOpenMaxRequests: halfOpenMax,
	}, nil
}

func parseBoolEnv(key string, def bool) (bool, error) {
	s := strings.TrimSpace(os.Getenv(key))
	if s == "" {
		return def, nil
	}
	v, err := strconv.ParseBool(s)
	if err != nil {
		return false, fmt.Errorf("%s: can boolean hop le, nhan %q", key, s)
	}
	return v, nil
}

func parsePositiveIntEnv(key string, def int) (int, error) {
	s := strings.TrimSpace(os.Getenv(key))
	if s == "" {
		return def, nil
	}
	v, err := strconv.Atoi(s)
	if err != nil || v <= 0 {
		return 0, fmt.Errorf("%s: phai la so nguyen > 0, nhan %q", key, s)
	}
	return v, nil
}

func parseRatioEnv(key string, def float64) (float64, error) {
	s := strings.TrimSpace(os.Getenv(key))
	if s == "" {
		return def, nil
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || v <= 0 || v > 1 {
		return 0, fmt.Errorf("%s: phai nam trong (0, 1], nhan %q", key, s)
	}
	return v, nil
}

func parseNonNegDurationEnv(key string, def time.Duration) (time.Duration, error) {
	s := strings.TrimSpace(os.Getenv(key))
	if s == "" {
		return def, nil
	}
	d, err := time.ParseDuration(s)
	if err != nil || d < 0 {
		return 0, fmt.Errorf("%s: duration >= 0 khong hop le %q", key, s)
	}
	return d, nil
}

func parsePositiveDurationEnv(key string, def time.Duration) (time.Duration, error) {
	s := strings.TrimSpace(os.Getenv(key))
	if s == "" {
		return def, nil
	}
	d, err := time.ParseDuration(s)
	if err != nil || d <= 0 {
		return 0, fmt.Errorf("%s: duration > 0 khong hop le %q", key, s)
	}
	return d, nil
}

// parseRate doc "rps:burst", vd "0.5:3". Rong thi lay mac dinh.
func parseRate(s string, def Rate) (Rate, error) {
	if s == "" {
		return def, nil
	}
	rps, burst, ok := strings.Cut(s, ":")
	if !ok {
		return Rate{}, fmt.Errorf("can dang rps:burst, nhan %q", s)
	}
	r, err := strconv.ParseFloat(rps, 64)
	if err != nil || r <= 0 {
		return Rate{}, fmt.Errorf("rps phai > 0, nhan %q", rps)
	}
	b, err := strconv.Atoi(burst)
	if err != nil || b < 1 {
		return Rate{}, fmt.Errorf("burst phai >= 1, nhan %q", burst)
	}
	return Rate{PerSecond: r, Burst: b}, nil
}

func getenv(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}
