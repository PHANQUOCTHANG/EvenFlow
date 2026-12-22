package antibotadapter_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	antibotadapter "github.com/eventflow/eventflow/services/ticketing/internal/adapter/antibot"
)

type captured struct {
	mu     sync.Mutex
	method string
	path   string
	ctype  string
	body   map[string]any
}

func serve(t *testing.T, status int, reply string) (*httptest.Server, *captured) {
	t.Helper()
	c := &captured{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c.mu.Lock()
		c.method, c.path, c.ctype = r.Method, r.URL.Path, r.Header.Get("Content-Type")
		_ = json.NewDecoder(r.Body).Decode(&c.body)
		c.mu.Unlock()
		w.WriteHeader(status)
		_, _ = w.Write([]byte(reply))
	}))
	t.Cleanup(srv.Close)
	return srv, c
}

func TestCheck_MapsPayloadAndReadsDecision(t *testing.T) {
	srv, c := serve(t, http.StatusOK, `{"allow":false,"challenge":true}`)
	cl := antibotadapter.NewClient(srv.URL+"/", time.Second)
	signals := map[string]any{
		"_ip":                "203.0.113.5",
		"_ua":                "Mozilla/5.0",
		"_device_fp":         "fp-9",
		"_turnstile_token":   "tok",
		"mouse_moves":        3,
		"render_to_click_ms": 420,
	}
	allow, challenge, err := cl.Check(context.Background(), "ev-1", "id-1", signals)
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	if allow || !challenge {
		t.Errorf("allow=%v challenge=%v, want false/true", allow, challenge)
	}
	if c.method != http.MethodPost || c.path != "/internal/v1/antibot/evaluate" || !strings.HasPrefix(c.ctype, "application/json") {
		t.Errorf("unexpected request: %s %s %s", c.method, c.path, c.ctype)
	}
	for k, want := range map[string]any{
		"event_id":        "ev-1",
		"identity_id":     "id-1",
		"ip":              "203.0.113.5",
		"user_agent":      "Mozilla/5.0",
		"device_fp":       "fp-9",
		"turnstile_token": "tok",
	} {
		if c.body[k] != want {
			t.Errorf("payload[%s] = %v, want %v", k, c.body[k], want)
		}
	}
	sig, _ := c.body["signals"].(map[string]any)
	if sig["mouse_moves"] != float64(3) || sig["render_to_click_ms"] != float64(420) {
		t.Errorf("signals not forwarded: %v", c.body["signals"])
	}
}

func TestCheck_FailOpenOnErrorsAndTimeout(t *testing.T) {
	cases := map[string]func(t *testing.T) string{
		"HTTP 500": func(t *testing.T) string {
			s, _ := serve(t, http.StatusInternalServerError, `{"allow":false}`)
			return s.URL
		},
		"invalid json": func(t *testing.T) string {
			s, _ := serve(t, http.StatusOK, `{not json`)
			return s.URL
		},
		"connection refused": func(t *testing.T) string {
			s := httptest.NewServer(http.NotFoundHandler())
			u := s.URL
			s.Close()
			return u
		},
	}
	for name, mk := range cases {
		t.Run(name, func(t *testing.T) {
			allow, challenge, err := antibotadapter.NewClient(mk(t), time.Second).Check(context.Background(), "ev", "id", nil)
			if err == nil || !allow || challenge {
				t.Errorf("want fail-open with err, got allow=%v challenge=%v err=%v", allow, challenge, err)
			}
		})
	}

	release := make(chan struct{})
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}))
	defer slow.Close()
	defer close(release)

	allow, challenge, err := antibotadapter.NewClient(slow.URL, 0).Check(context.Background(), "ev", "id", nil)
	if err == nil || !allow || challenge {
		t.Fatalf("timeout must fail open, got allow=%v challenge=%v err=%v", allow, challenge, err)
	}
}

func TestCheck_CancelledContextAndUnmarshalableSignals(t *testing.T) {
	srv, c := serve(t, http.StatusOK, `{"allow":false}`)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if allow, challenge, err := antibotadapter.NewClient(srv.URL, time.Second).Check(ctx, "ev", "id", nil); err == nil || !allow || challenge {
		t.Fatalf("cancelled ctx must fail open: allow=%v challenge=%v err=%v", allow, challenge, err)
	}
	if allow, challenge, err := antibotadapter.NewClient(srv.URL, time.Second).Check(context.Background(), "ev", "id", map[string]any{"bad": make(chan int)}); err == nil || !allow || challenge {
		t.Fatalf("unmarshalable signals must fail open: allow=%v challenge=%v err=%v", allow, challenge, err)
	}
	if c.method != "" {
		t.Error("must not issue HTTP request on unmarshalable signals")
	}
}
