package turnstile

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// fakeSiteverify gia lap endpoint siteverify cua Cloudflare va ghi lai form nhan duoc.
type fakeSiteverify struct {
	*httptest.Server
	mu    sync.Mutex
	form  url.Values
	ctype string
	calls atomic.Int32
}

func newFakeSiteverify(t *testing.T, handle func(w http.ResponseWriter)) *fakeSiteverify {
	t.Helper()
	f := &fakeSiteverify{}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.calls.Add(1)
		if r.Method != http.MethodPost {
			http.Error(w, "method", http.StatusMethodNotAllowed)
			return
		}
		if err := r.ParseForm(); err != nil {
			http.Error(w, "form", http.StatusBadRequest)
			return
		}
		f.mu.Lock()
		f.form, f.ctype = r.PostForm, r.Header.Get("Content-Type")
		f.mu.Unlock()
		handle(w)
	}))
	t.Cleanup(f.Close)
	return f
}

func reply(body string) func(http.ResponseWriter) {
	return func(w http.ResponseWriter) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(body))
	}
}

// Token rong / toan khoang trang thi khong goi Cloudflare (khong ton quota, khong cham do tre).
func TestVerify_TokenRongKhongGoiMang(t *testing.T) {
	srv := newFakeSiteverify(t, reply(`{"success":true}`))
	v := NewVerifier("secret", false, srv.URL, time.Second)
	for _, tok := range []string{"", "   ", "\t\n"} {
		ok, err := v.Verify(context.Background(), tok, "203.0.113.7")
		if ok || err != nil {
			t.Fatalf("token %q: ok=%v err=%v, muon false/nil", tok, ok, err)
		}
	}
	if n := srv.calls.Load(); n != 0 {
		t.Fatalf("goi siteverify %d lan voi token rong", n)
	}
}

// Che do mock (local / chua co secret): moi token deu qua tru "invalid-turnstile"; khong goi mang.
func TestVerify_CheDoMock(t *testing.T) {
	srv := newFakeSiteverify(t, reply(`{"success":false}`))
	for name, v := range map[string]*Verifier{
		"mock=true":    NewVerifier("secret", true, srv.URL, time.Second),
		"secret trong": NewVerifier("", false, srv.URL, time.Second),
	} {
		t.Run(name, func(t *testing.T) {
			if ok, err := v.Verify(context.Background(), "any-token", ""); !ok || err != nil {
				t.Fatalf("token hop le: ok=%v err=%v", ok, err)
			}
			if ok, err := v.Verify(context.Background(), "  invalid-turnstile ", ""); ok || err != nil {
				t.Fatalf("invalid-turnstile: ok=%v err=%v, muon false", ok, err)
			}
		})
	}
	if n := srv.calls.Load(); n != 0 {
		t.Fatalf("che do mock ma van goi siteverify %d lan", n)
	}
}

// Goi that: gui form-urlencoded dung secret / response (da trim) / remoteip.
func TestVerify_GuiDungFormChoCloudflare(t *testing.T) {
	srv := newFakeSiteverify(t, reply(`{"success":true,"hostname":"eventflow.vn"}`))
	v := NewVerifier("s3cret", false, srv.URL, time.Second)

	ok, err := v.Verify(context.Background(), "  tok-abc  ", "203.0.113.7")
	if !ok || err != nil {
		t.Fatalf("ok=%v err=%v, muon true", ok, err)
	}
	srv.mu.Lock()
	defer srv.mu.Unlock()
	if srv.ctype != "application/x-www-form-urlencoded" {
		t.Fatalf("Content-Type = %q", srv.ctype)
	}
	if srv.form.Get("secret") != "s3cret" || srv.form.Get("response") != "tok-abc" || srv.form.Get("remoteip") != "203.0.113.7" {
		t.Fatalf("form = %v", srv.form)
	}
}

// Khong biet IP thi khong gui truong remoteip rong (Cloudflare coi do la IP sai).
func TestVerify_KhongCoIPThiBoRemoteip(t *testing.T) {
	srv := newFakeSiteverify(t, reply(`{"success":true}`))
	v := NewVerifier("s3cret", false, srv.URL, time.Second)
	if _, err := v.Verify(context.Background(), "tok", ""); err != nil {
		t.Fatal(err)
	}
	srv.mu.Lock()
	defer srv.mu.Unlock()
	if _, has := srv.form["remoteip"]; has {
		t.Fatalf("form co remoteip khi khong co IP: %v", srv.form)
	}
}

func TestVerify_CloudflareTuChoi(t *testing.T) {
	srv := newFakeSiteverify(t, reply(`{"success":false,"error-codes":["invalid-input-response"]}`))
	v := NewVerifier("s3cret", false, srv.URL, time.Second)
	if ok, err := v.Verify(context.Background(), "tok", "203.0.113.7"); ok || err != nil {
		t.Fatalf("ok=%v err=%v, muon false/nil", ok, err)
	}
}

// Phan hoi khong phai JSON (vd trang loi HTML cua proxy) la loi, khong duoc coi la qua.
func TestVerify_PhanHoiHongLaLoi(t *testing.T) {
	srv := newFakeSiteverify(t, func(w http.ResponseWriter) {
		w.WriteHeader(http.StatusBadGateway)
		_, _ = w.Write([]byte("<html>502 Bad Gateway</html>"))
	})
	v := NewVerifier("s3cret", false, srv.URL, time.Second)
	if ok, err := v.Verify(context.Background(), "tok", ""); ok || err == nil {
		t.Fatalf("ok=%v err=%v, muon false + loi", ok, err)
	}
}

// Cloudflare cham qua timeout: tra loi trong gioi han chu khong treo duong nong in-path.
func TestVerify_QuaTimeoutLaLoi(t *testing.T) {
	release := make(chan struct{})
	srv := newFakeSiteverify(t, func(w http.ResponseWriter) {
		<-release
		reply(`{"success":true}`)(w)
	})
	defer close(release)
	v := NewVerifier("s3cret", false, srv.URL, 50*time.Millisecond)

	start := time.Now()
	ok, err := v.Verify(context.Background(), "tok", "")
	if ok || err == nil {
		t.Fatalf("ok=%v err=%v, muon false + loi timeout", ok, err)
	}
	if d := time.Since(start); d > time.Second {
		t.Fatalf("Verify mat %v, timeout 50ms khong duoc ton trong", d)
	}
}

// Context cua request bi huy thi dung ngay.
func TestVerify_ContextHuyLaLoi(t *testing.T) {
	srv := newFakeSiteverify(t, reply(`{"success":true}`))
	v := NewVerifier("s3cret", false, srv.URL, time.Second)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if ok, err := v.Verify(ctx, "tok", ""); ok || err == nil {
		t.Fatalf("ok=%v err=%v, muon false + loi", ok, err)
	}
}

func TestVerify_KhongKetNoiDuocLaLoi(t *testing.T) {
	srv := newFakeSiteverify(t, reply(`{"success":true}`))
	addr := srv.URL
	srv.Close()
	v := NewVerifier("s3cret", false, addr, time.Second)
	if ok, err := v.Verify(context.Background(), "tok", ""); ok || err == nil {
		t.Fatalf("ok=%v err=%v, muon false + loi", ok, err)
	}
}

func TestVerify_URLHongLaLoi(t *testing.T) {
	v := NewVerifier("s3cret", false, "://khong-phai-url", time.Second)
	if ok, err := v.Verify(context.Background(), "tok", ""); ok || err == nil {
		t.Fatalf("ok=%v err=%v, muon false + loi", ok, err)
	}
}

// timeout <= 0 roi ve 1.5s; khong bao gio de http.Client khong co timeout tren duong nong.
func TestNewVerifier_TimeoutMacDinh(t *testing.T) {
	for _, d := range []time.Duration{0, -time.Second} {
		if got := NewVerifier("s", false, "http://x", d).client.Timeout; got != 1500*time.Millisecond {
			t.Fatalf("timeout(%v) = %v, muon 1.5s", d, got)
		}
	}
	if got := NewVerifier("s", false, "http://x", 300*time.Millisecond).client.Timeout; got != 300*time.Millisecond {
		t.Fatalf("timeout = %v, muon 300ms", got)
	}
}
