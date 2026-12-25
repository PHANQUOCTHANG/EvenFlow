package httpx_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/eventflow/eventflow/libs/go/httpx"
)

// Bo sung cho circuit breaker va load shedder: gia tri mac dinh, thong bao loi,
// phan loai loi upstream va do tre (EWMA) bien thanh ap luc shed.

func TestCircuitState_String(t *testing.T) {
	cases := map[httpx.CircuitState]string{
		httpx.StateClosed:      "closed",
		httpx.StateOpen:        "open",
		httpx.StateHalfOpen:    "half_open",
		httpx.CircuitState(99): "unknown",
	}
	for s, want := range cases {
		if got := s.String(); got != want {
			t.Errorf("CircuitState(%d).String() = %q, want %q", int32(s), got, want)
		}
	}
}

func TestCircuitOpenError_NoiDungVaUnwrap(t *testing.T) {
	var err error = &httpx.CircuitOpenError{Name: "payment", RetryAfter: 1500 * time.Millisecond}
	msg := err.Error()
	if !strings.Contains(msg, `"payment"`) || !strings.Contains(msg, "1.5s") {
		t.Errorf("thong bao thieu ten circuit / thoi gian cho: %q", msg)
	}
	if !errors.Is(err, httpx.ErrCircuitOpen) {
		t.Error("CircuitOpenError phai unwrap ve ErrCircuitOpen")
	}
}

func TestCircuitBreaker_GiaTriMacDinh(t *testing.T) {
	// Mac dinh: 5 loi lien tiep mo mach, 10s thu lai, 2 request thu o half-open.
	now := time.Unix(1_700_000_000, 0)
	cb := httpx.NewCircuitBreaker(httpx.CircuitBreakerConfig{Name: "x", Clock: func() time.Time { return now }})

	for i := 0; i < 4; i++ {
		done, err := cb.Allow()
		if err != nil {
			t.Fatal(err)
		}
		done(false)
	}
	if cb.State() != httpx.StateClosed {
		t.Fatalf("4 loi chua du mo mach (nguong mac dinh 5), state = %s", cb.State())
	}
	done, _ := cb.Allow()
	done(false)
	if cb.State() != httpx.StateOpen {
		t.Fatalf("5 loi lien tiep phai mo mach, state = %s", cb.State())
	}

	now = now.Add(9 * time.Second)
	if _, err := cb.Allow(); err == nil {
		t.Fatal("chua het 10s thi van phai chan")
	}
	now = now.Add(2 * time.Second)
	if cb.State() != httpx.StateHalfOpen {
		t.Errorf("sau 10s state phai la half_open, nhan %s", cb.State())
	}
	// half-open cho toi da 2 request thu, request thu 3 bi chan.
	d1, err1 := cb.Allow()
	d2, err2 := cb.Allow()
	_, err3 := cb.Allow()
	if err1 != nil || err2 != nil {
		t.Fatalf("2 request thu dau phai qua: %v %v", err1, err2)
	}
	var open *httpx.CircuitOpenError
	if !errors.As(err3, &open) {
		t.Fatalf("request thu 3 phai bi CircuitOpenError, nhan %v", err3)
	}
	d1(true)
	d2(true)
	if cb.State() != httpx.StateClosed {
		t.Errorf("2 thanh cong o half-open phai dong mach, state = %s", cb.State())
	}
}

func TestCircuitBreaker_DoneGoiNhieuLanChiTinhMotLan(t *testing.T) {
	cb := httpx.NewCircuitBreaker(httpx.CircuitBreakerConfig{FailureThreshold: 2})
	done, _ := cb.Allow()
	done(false)
	done(false) // goi lai khong duoc tinh them loi thu hai
	if cb.State() != httpx.StateClosed {
		t.Errorf("done goi lai khong duoc tinh them, state = %s", cb.State())
	}
}

func TestDefaultShouldTrip(t *testing.T) {
	cases := []struct {
		name string
		resp *http.Response
		err  error
		want bool
	}{
		{"loi mang", nil, errors.New("connection refused"), true},
		{"client huy", nil, context.Canceled, false},
		{"client huy bi boc", nil, errors.Join(errors.New("x"), context.Canceled), false},
		{"deadline vuot", nil, context.DeadlineExceeded, true},
		{"500", &http.Response{StatusCode: 500}, nil, true},
		{"503", &http.Response{StatusCode: 503}, nil, true},
		{"404 la loi nghiep vu", &http.Response{StatusCode: 404}, nil, false},
		{"200", &http.Response{StatusCode: 200}, nil, false},
		{"khong resp khong loi", nil, nil, false},
	}
	for _, c := range cases {
		if got := httpx.DefaultShouldTrip(c.resp, c.err); got != c.want {
			t.Errorf("%s: DefaultShouldTrip = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestCircuitBreakerTransport_CbNilTraVeBase(t *testing.T) {
	base := fakeRoundTripper{fn: func(*http.Request) (*http.Response, error) { return nil, nil }}
	got := httpx.NewCircuitBreakerTransport(base, nil)
	if _, ok := got.(fakeRoundTripper); !ok {
		t.Errorf("cb nil phai tra ve base nguyen ven, nhan %T", got)
	}
	if got := httpx.NewCircuitBreakerTransport(nil, nil); got != http.DefaultTransport {
		t.Error("base nil va cb nil phai tra http.DefaultTransport")
	}
}

func TestCircuitBreakerTransport_WithShouldTripTuyChinh(t *testing.T) {
	cb := httpx.NewCircuitBreaker(httpx.CircuitBreakerConfig{FailureThreshold: 1})
	base := fakeRoundTripper{fn: func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusTooManyRequests, Body: http.NoBody}, nil
	}}
	// 429 mac dinh khong mo mach; thay ham de coi 429 la su co.
	tr := httpx.NewCircuitBreakerTransport(base, cb,
		httpx.WithShouldTrip(nil), // nil phai duoc bo qua, giu ham mac dinh
		httpx.WithShouldTrip(func(r *http.Response, _ error) bool { return r != nil && r.StatusCode == 429 }))

	req := httptest.NewRequest(http.MethodGet, "http://upstream/x", nil)
	resp, err := tr.RoundTrip(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if cb.State() != httpx.StateOpen {
		t.Errorf("ham shouldTrip tuy chinh phai mo mach, state = %s", cb.State())
	}
	if _, err := tr.RoundTrip(req); !errors.Is(err, httpx.ErrCircuitOpen) {
		t.Errorf("request tiep theo phai fail nhanh, nhan %v", err)
	}
}

func TestCircuitBreakerTransport_PanicCuaBaseTinhLaLoi(t *testing.T) {
	cb := httpx.NewCircuitBreaker(httpx.CircuitBreakerConfig{FailureThreshold: 1})
	base := fakeRoundTripper{fn: func(*http.Request) (*http.Response, error) { panic("boom") }}
	tr := httpx.NewCircuitBreakerTransport(base, cb)

	func() {
		defer func() { _ = recover() }()
		_, _ = tr.RoundTrip(httptest.NewRequest(http.MethodGet, "http://upstream/x", nil))
	}()
	if cb.State() != httpx.StateOpen {
		t.Errorf("panic phai duoc ghi nhan la that bai (khong ro ri slot), state = %s", cb.State())
	}
}

func TestPriority_String(t *testing.T) {
	cases := map[httpx.Priority]string{
		httpx.PriorityLow:      "low",
		httpx.PriorityNormal:   "normal",
		httpx.PriorityHigh:     "high",
		httpx.PriorityCritical: "critical",
		httpx.Priority(42):     "unknown",
	}
	for p, want := range cases {
		if got := p.String(); got != want {
			t.Errorf("Priority(%d).String() = %q, want %q", int(p), got, want)
		}
	}
}

func TestLoadShedder_EWMALatencyVaApLucTuDoTre(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	var clock = func() time.Time { return now }
	s := httpx.NewLoadShedder(httpx.ShedConfig{
		MaxInFlight:     1000,
		OverloadLatency: 100 * time.Millisecond,
		Clock:           clock,
	})
	if s.EWMALatency() != 0 {
		t.Fatalf("chua co mau thi EWMA = 0, nhan %v", s.EWMALatency())
	}

	// Mot request cham gap 3 lan nguong: ap luc do tre phai tran 1.0 (clamp) va shed ca High.
	release, ok, _ := s.Acquire(httpx.PriorityNormal, false)
	if !ok {
		t.Fatal("request dau tien phai qua")
	}
	now = now.Add(300 * time.Millisecond)
	release(true)
	if got := s.EWMALatency(); got != 300*time.Millisecond {
		t.Errorf("mau dau tien dat thang EWMA = 300ms, nhan %v", got)
	}
	if _, ok, _ := s.Acquire(httpx.PriorityHigh, false); ok {
		t.Error("do tre >= 2x nguong phai shed ca muc High")
	}
	if rel, ok, _ := s.Acquire(httpx.PriorityCritical, false); !ok {
		t.Error("Critical khong bao gio bi shed")
	} else {
		rel(false)
	}

	// Mau thu hai tron theo he so 0.2.
	rel, ok, _ := s.Acquire(httpx.PriorityCritical, false)
	if !ok {
		t.Fatal("critical phai qua")
	}
	now = now.Add(100 * time.Millisecond)
	rel(true)
	if got := s.EWMALatency(); got < 100*time.Millisecond || got > 300*time.Millisecond {
		t.Errorf("EWMA sau mau thu hai phai nam giua 2 mau, nhan %v", got)
	}

	// Het tai: tin hieu tu ha ve gan 0 sau nhieu hang so thoi gian.
	now = now.Add(2 * time.Minute)
	if got := s.EWMALatency(); got > time.Millisecond {
		t.Errorf("EWMA phai suy giam ve ~0 khi idle, nhan %v", got)
	}
}

func TestLoadShedder_RetryAfterTheoMucUuTien(t *testing.T) {
	// MaxInFlight=1 va giu 1 slot: ap luc 1.0 shed moi muc co nguong.
	s := httpx.NewLoadShedder(httpx.ShedConfig{MaxInFlight: 1, RetryAfterSeconds: 4})
	hold, ok, _ := s.Acquire(httpx.PriorityCritical, false)
	if !ok {
		t.Fatal("critical phai qua")
	}
	defer hold(false)

	want := map[httpx.Priority]int{
		httpx.PriorityLow:    8, // gap doi: nhuong cho muc cao hon
		httpx.PriorityNormal: 4,
		httpx.PriorityHigh:   3, // thu lai som hon
	}
	for p, w := range want {
		_, ok, retry := s.Acquire(p, false)
		if ok {
			t.Fatalf("%s phai bi shed khi ap luc 1.0", p)
		}
		if retry != w {
			t.Errorf("%s: Retry-After = %d, want %d", p, retry, w)
		}
	}
}

func TestLoadShedder_RetryAfterHighToiThieu1(t *testing.T) {
	s := httpx.NewLoadShedder(httpx.ShedConfig{MaxInFlight: 1, RetryAfterSeconds: 1})
	hold, _, _ := s.Acquire(httpx.PriorityCritical, false)
	defer hold(false)
	if _, ok, retry := s.Acquire(httpx.PriorityHigh, false); ok || retry != 1 {
		t.Errorf("ok=%v retry=%d, mong shed va Retry-After >= 1", ok, retry)
	}
}

func TestLoadShedder_NguongTuyChinhGhiDeMacDinh(t *testing.T) {
	s := httpx.NewLoadShedder(httpx.ShedConfig{
		MaxInFlight: 10,
		Thresholds:  map[httpx.Priority]float64{httpx.PriorityLow: 0.1},
	})
	hold, ok, _ := s.Acquire(httpx.PriorityNormal, false)
	if !ok {
		t.Fatal("normal phai qua luc dau")
	}
	defer hold(false)
	// 1/10 = 0.1 >= nguong Low tuy chinh -> shed Low; Normal van o nguong mac dinh 0.75.
	if _, ok, _ := s.Acquire(httpx.PriorityLow, false); ok {
		t.Error("Low phai bi shed theo nguong tuy chinh 0.1")
	}
	if rel, ok, _ := s.Acquire(httpx.PriorityNormal, false); !ok {
		t.Error("Normal giu nguong mac dinh nen van qua")
	} else {
		rel(false)
	}
}
