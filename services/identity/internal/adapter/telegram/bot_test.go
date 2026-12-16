package telegram_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/eventflow/eventflow/services/identity/internal/adapter/telegram"
)

// memRedis la redis.Client trong bo nho: bot chi doc OTP.
type memRedis struct{ otps map[string]string }

func (m memRedis) SetOTP(context.Context, string, string, time.Duration) error { return nil }
func (m memRedis) GetOTP(_ context.Context, id string) (string, error) {
	if v, ok := m.otps[id]; ok {
		return v, nil
	}
	return "", context.DeadlineExceeded // loi bat ky: bot phai coi nhu khong co OTP
}
func (m memRedis) DeleteOTP(context.Context, string) error { return nil }
func (m memRedis) IncrementRateLimit(context.Context, string, time.Duration) (int64, error) {
	return 0, nil
}

// fakeAPI gia lap Telegram Bot API: tra getMe, phat updates mot lan, ghi lai sendMessage theo chat.
type fakeAPI struct {
	mu      sync.Mutex
	updates []map[string]any
	served  bool
	sent    map[int64]map[string]any
}

func (f *fakeAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	method := r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:]
	body, _ := io.ReadAll(r.Body)
	ok := func(result any) { _ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "result": result}) }
	switch method {
	case "getMe":
		ok(map[string]any{"id": 1, "is_bot": true, "username": "ef_test_bot", "first_name": "EF"})
	case "getUpdates":
		f.mu.Lock()
		u := f.updates
		if f.served {
			u = []map[string]any{}
		}
		f.served = true
		f.mu.Unlock()
		if len(u) == 0 {
			time.Sleep(30 * time.Millisecond)
		}
		ok(u)
	case "sendMessage":
		var p map[string]any
		if json.Unmarshal(body, &p) != nil {
			vals, _ := url.ParseQuery(string(body))
			p = map[string]any{"chat_id": vals.Get("chat_id"), "text": vals.Get("text")}
		}
		chat, _ := p["chat_id"].(float64)
		if s, isStr := p["chat_id"].(string); isStr {
			var n json.Number = json.Number(s)
			c, _ := n.Int64()
			chat = float64(c)
		}
		f.mu.Lock()
		f.sent[int64(chat)] = p
		f.mu.Unlock()
		ok(map[string]any{"message_id": 9, "chat": map[string]any{"id": int64(chat), "type": "private"}, "date": 1})
	default:
		ok(true)
	}
}

// reroute chuyen moi request toi api.telegram.org sang server gia lap.
type reroute struct {
	target *url.URL
	next   http.RoundTripper
}

func (rt reroute) RoundTrip(r *http.Request) (*http.Response, error) {
	r2 := r.Clone(r.Context())
	r2.URL.Scheme, r2.URL.Host = rt.target.Scheme, rt.target.Host
	return rt.next.RoundTrip(r2)
}

func contactUpdate(id int, chat int64, phone string) map[string]any {
	return map[string]any{"update_id": id, "message": map[string]any{
		"message_id": id, "date": 1,
		"chat":    map[string]any{"id": chat, "type": "private"},
		"from":    map[string]any{"id": chat, "is_bot": false, "first_name": "U"},
		"contact": map[string]any{"phone_number": phone, "first_name": "U", "user_id": chat},
	}}
}

func TestNewBot_TokenRong(t *testing.T) {
	if b, err := telegram.NewBot("", memRedis{}); err == nil || b != nil {
		t.Fatalf("token rong phai bi tu choi, nhan %v %v", b, err)
	}
}

func TestNewBot_GetMeLoi(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":false,"error_code":401,"description":"Unauthorized"}`))
	}))
	defer srv.Close()
	old := http.DefaultTransport
	u, _ := url.Parse(srv.URL)
	http.DefaultTransport = reroute{u, old}
	defer func() { http.DefaultTransport = old }()

	if b, err := telegram.NewBot("sai-token", memRedis{}); err == nil || b != nil {
		t.Fatalf("token bi Telegram tu choi phai tra loi, nhan %v %v", b, err)
	}
}

func TestBot_TraOTPTheoSoDienThoaiChiaSe(t *testing.T) {
	api := &fakeAPI{sent: map[int64]map[string]any{}}
	api.updates = []map[string]any{
		{"update_id": 1, "message": map[string]any{
			"message_id": 1, "date": 1,
			"chat": map[string]any{"id": 100, "type": "private"},
			"from": map[string]any{"id": 100, "is_bot": false, "first_name": "U"},
			"text": "/start", "entities": []any{map[string]any{"type": "bot_command", "offset": 0, "length": 6}},
		}},
		// Dang ky: web luu otp theo "0912..."; Telegram gui "+84 912..." -> thu ca hai dang.
		contactUpdate(2, 200, "+84 912000001"),
		// Quen mat khau: khoa reset_<so>, dang 84...; nguoi dung chia se "0912..."
		contactUpdate(3, 300, "0912000002"),
		// Khong co yeu cau nao.
		contactUpdate(4, 400, "+84912999999"),
	}
	srv := httptest.NewServer(api)
	defer srv.Close()
	old := http.DefaultTransport
	u, _ := url.Parse(srv.URL)
	http.DefaultTransport = reroute{u, old}
	defer func() { http.DefaultTransport = old }()

	rds := memRedis{otps: map[string]string{
		"0912000001":        "111111",
		"reset_84912000002": "222222",
	}}
	bot, err := telegram.NewBot("123:abc", rds)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() { bot.Start(); close(done) }()

	deadline := time.After(8 * time.Second)
	for {
		api.mu.Lock()
		n := len(api.sent)
		api.mu.Unlock()
		if n == 4 {
			break
		}
		select {
		case <-deadline:
			t.Fatalf("chi nhan %d/4 tin nhan tra loi", n)
		case <-time.After(20 * time.Millisecond):
		}
	}
	bot.Stop()
	select {
	case <-done:
	case <-time.After(15 * time.Second):
		t.Fatal("Stop khong dung Start")
	}

	text := func(chat int64) string { s, _ := api.sent[chat]["text"].(string); return s }
	if !strings.Contains(text(100), "Chào mừng") || api.sent[100]["reply_markup"] == nil {
		t.Fatalf("/start phai gui loi chao kem nut chia se so: %v", api.sent[100])
	}
	if t2 := text(200); !strings.Contains(t2, "111111") || !strings.Contains(t2, "0912000001") {
		t.Fatalf("OTP dang ky sai: %q", t2)
	}
	if t3 := text(300); !strings.Contains(t3, "222222") || !strings.Contains(t3, "84912000002") {
		t.Fatalf("OTP quen mat khau sai: %q", t3)
	}
	if t4 := text(400); strings.Contains(t4, "OTP của bạn") || !strings.Contains(t4, "Không tìm thấy") {
		t.Fatalf("so khong co yeu cau phai bao khong tim thay: %q", t4)
	}
}
