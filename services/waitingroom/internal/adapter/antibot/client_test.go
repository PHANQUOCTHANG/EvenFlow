package antibotadapter_test

// EV-205 - Client HTTP toi antibot-svc: map dung payload, doc quyet dinh, va FAIL-OPEN khi antibot loi/cham
// (loi tra ve allow=true de phong cho khong bi chan khi antibot ngung).

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	antibotadapter "github.com/eventflow/eventflow/services/waitingroom/internal/adapter/antibot"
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
	// Dau "/" cuoi cua baseURL bi cat de khong tao "//internal/...".
	cl := antibotadapter.NewClient(srv.URL+"/", time.Second)
	signals := map[string]any{
		"_ip": "203.0.113.5", "_ua": "Mozilla/5.0", "_device_fp": "fp-9", "_turnstile_token": "tok",
		"mouse_moves": 3,
	}
	allow, challenge, slowLane, err := cl.Check(context.Background(), "ev-1", "id-1", signals)
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	if allow || !challenge || slowLane {
		t.Errorf("allow=%v challenge=%v slowLane=%v, mong false/true/false theo phan hoi antibot", allow, challenge, slowLane)
	}
	if c.method != http.MethodPost || c.path != "/internal/v1/antibot/evaluate" || !strings.HasPrefix(c.ctype, "application/json") {
		t.Errorf("request sai: %s %s %s", c.method, c.path, c.ctype)
	}
	for k, want := range map[string]any{
		"event_id": "ev-1", "identity_id": "id-1", "ip": "203.0.113.5", "user_agent": "Mozilla/5.0",
		"device_fp": "fp-9", "turnstile_token": "tok",
	} {
		if c.body[k] != want {
			t.Errorf("payload[%s] = %v, mong %v", k, c.body[k], want)
		}
	}
	sig, _ := c.body["signals"].(map[string]any)
	if sig["mouse_moves"] != float64(3) {
		t.Errorf("signals khong duoc chuyen tiep: %v", c.body["signals"])
	}
}

// EV-176: doc dung co slow_lane tu antibot-svc (shadow slow lane 0.60..0.85) va block (allow=false).
func TestCheck_ReadsSlowLane(t *testing.T) {
	t.Run("slow_lane true", func(t *testing.T) {
		srv, _ := serve(t, http.StatusOK, `{"allow":true,"challenge":false,"slow_lane":true}`)
		allow, challenge, slowLane, err := antibotadapter.NewClient(srv.URL, time.Second).Check(context.Background(), "ev-1", "id-1", nil)
		if err != nil {
			t.Fatalf("Check: %v", err)
		}
		if !allow || challenge || !slowLane {
			t.Fatalf("allow=%v challenge=%v slowLane=%v, mong true/false/true", allow, challenge, slowLane)
		}
	})

	t.Run("block khong slow_lane", func(t *testing.T) {
		srv, _ := serve(t, http.StatusOK, `{"allow":false,"challenge":false,"slow_lane":false}`)
		allow, challenge, slowLane, err := antibotadapter.NewClient(srv.URL, time.Second).Check(context.Background(), "ev-1", "id-1", nil)
		if err != nil {
			t.Fatalf("Check: %v", err)
		}
		if allow || challenge || slowLane {
			t.Fatalf("allow=%v challenge=%v slowLane=%v, mong false/false/false", allow, challenge, slowLane)
		}
	})
}

// Khong co _ip/_ua/... thi payload khong chua cac truong do.
func TestCheck_OmitsOptionalFields(t *testing.T) {
	srv, c := serve(t, http.StatusOK, `{"allow":true,"challenge":false}`)
	allow, challenge, slowLane, err := antibotadapter.NewClient(srv.URL, time.Second).Check(context.Background(), "ev", "id", map[string]any{"x": 1})
	if err != nil || !allow || challenge || slowLane {
		t.Fatalf("allow=%v challenge=%v slowLane=%v err=%v", allow, challenge, slowLane, err)
	}
	for _, k := range []string{"ip", "user_agent", "device_fp", "turnstile_token"} {
		if _, ok := c.body[k]; ok {
			t.Errorf("khong duoc gui %q khi khong co tin hieu", k)
		}
	}
}

// Fail-open: moi loi tu antibot deu tra allow=true (kem loi de caller ghi log), khong chan nguoi mua that.
func TestCheck_FailOpen(t *testing.T) {
	cases := map[string]func(t *testing.T) string{
		"HTTP 500": func(t *testing.T) string {
			s, _ := serve(t, http.StatusInternalServerError, `{"allow":false}`)
			return s.URL
		},
		"HTTP 429": func(t *testing.T) string { s, _ := serve(t, http.StatusTooManyRequests, ``); return s.URL },
		"body hong": func(t *testing.T) string {
			s, _ := serve(t, http.StatusOK, `{not json`)
			return s.URL
		},
		"ket noi bi tu choi": func(t *testing.T) string {
			s := httptest.NewServer(http.NotFoundHandler())
			u := s.URL
			s.Close()
			return u
		},
		"URL sai": func(t *testing.T) string { return "http://bad host:99999" },
	}
	for name, mk := range cases {
		t.Run(name, func(t *testing.T) {
			allow, challenge, slowLane, err := antibotadapter.NewClient(mk(t), time.Second).Check(context.Background(), "ev", "id", nil)
			if err == nil {
				t.Error("mong tra loi de caller ghi nhan")
			}
			if !allow || challenge || slowLane {
				t.Errorf("fail-open: allow=%v challenge=%v slowLane=%v, mong true/false/false", allow, challenge, slowLane)
			}
		})
	}
}

// Timeout ngan: antibot cham hon timeout => fail-open, khong treo request join.
func TestCheck_TimeoutIsFailOpen(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}))
	defer srv.Close()
	defer close(release)

	start := time.Now()
	allow, challenge, slowLane, err := antibotadapter.NewClient(srv.URL, 50*time.Millisecond).Check(context.Background(), "ev", "id", nil)
	if err == nil || !allow || challenge || slowLane {
		t.Fatalf("allow=%v challenge=%v slowLane=%v err=%v, mong fail-open kem loi", allow, challenge, slowLane, err)
	}
	if d := time.Since(start); d > 2*time.Second {
		t.Errorf("Check treo %v, timeout khong co tac dung", d)
	}
}

// timeout <= 0 dung mac dinh ngan (20ms) thay vi khong gioi han.
func TestNewClient_NonPositiveTimeout_DefaultsToShort(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}))
	defer srv.Close()
	defer close(release)

	start := time.Now()
	allow, _, slowLane, err := antibotadapter.NewClient(srv.URL, 0).Check(context.Background(), "ev", "id", nil)
	if err == nil || !allow || slowLane {
		t.Fatalf("allow=%v slowLane=%v err=%v, mong fail-open kem loi", allow, slowLane, err)
	}
	if d := time.Since(start); d > 2*time.Second {
		t.Errorf("timeout mac dinh khong ap dung, treo %v", d)
	}
}

// Context da huy => tra loi, van fail-open.
func TestCheck_CancelledContext(t *testing.T) {
	srv, _ := serve(t, http.StatusOK, `{"allow":false}`)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	allow, _, slowLane, err := antibotadapter.NewClient(srv.URL, time.Second).Check(ctx, "ev", "id", nil)
	if err == nil || !allow || slowLane {
		t.Fatalf("allow=%v slowLane=%v err=%v", allow, slowLane, err)
	}
}

// signals khong ma hoa JSON duoc => fail-open voi loi, khong goi mang.
func TestCheck_UnmarshalableSignals(t *testing.T) {
	srv, c := serve(t, http.StatusOK, `{"allow":false}`)
	allow, challenge, slowLane, err := antibotadapter.NewClient(srv.URL, time.Second).Check(context.Background(), "ev", "id",
		map[string]any{"bad": make(chan int)})
	if err == nil || !allow || challenge || slowLane {
		t.Fatalf("allow=%v challenge=%v slowLane=%v err=%v", allow, challenge, slowLane, err)
	}
	if c.method != "" {
		t.Error("khong duoc goi antibot khi khong ma hoa duoc payload")
	}
}
