package httpx_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/eventflow/eventflow/libs/go/httpx"
)

type fakeRoundTripper struct {
	fn func(*http.Request) (*http.Response, error)
}

func (f fakeRoundTripper) RoundTrip(r *http.Request) (*http.Response, error) {
	return f.fn(r)
}

func TestCircuitBreaker_StateTransitions(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	var transitions []string
	var mu sync.Mutex

	cb := httpx.NewCircuitBreaker(httpx.CircuitBreakerConfig{
		Name:                "payment",
		FailureThreshold:    3,
		OpenTimeout:         10 * time.Second,
		HalfOpenMaxRequests: 2,
		Clock:               func() time.Time { return now },
		OnStateChange: func(name string, from, to httpx.CircuitState) {
			mu.Lock()
			defer mu.Unlock()
			transitions = append(transitions, name+":"+from.String()+"->"+to.String())
		},
	})

	if cb.State() != httpx.StateClosed {
		t.Fatalf("initial state = %s, want closed", cb.State())
	}

	// 2 failures then 1 success resets consecutive failures.
	for range 2 {
		done, err := cb.Allow()
		if err != nil {
			t.Fatalf("unexpected allow err: %v", err)
		}
		done(false)
	}
	done, err := cb.Allow()
	if err != nil {
		t.Fatalf("unexpected allow err: %v", err)
	}
	done(true)
	if cb.State() != httpx.StateClosed {
		t.Fatalf("state after reset = %s, want closed", cb.State())
	}

	// 3 consecutive failures trip Closed -> Open.
	for range 3 {
		d, err := cb.Allow()
		if err != nil {
			t.Fatalf("unexpected allow err: %v", err)
		}
		d(false)
	}
	if cb.State() != httpx.StateOpen {
		t.Fatalf("state = %s, want open", cb.State())
	}

	// While open and before cooldown, requests are rejected with CircuitOpenError.
	now = now.Add(4 * time.Second)
	_, err = cb.Allow()
	if !errors.Is(err, httpx.ErrCircuitOpen) {
		t.Fatalf("err = %v, want ErrCircuitOpen", err)
	}
	var openErr *httpx.CircuitOpenError
	if !errors.As(err, &openErr) || openErr.RetryAfter != 6*time.Second {
		t.Fatalf("openErr = %+v, want RetryAfter=6s", openErr)
	}

	// After cooldown -> HalfOpen, probe fails -> immediately back to Open.
	now = now.Add(6 * time.Second)
	if cb.State() != httpx.StateHalfOpen {
		t.Fatalf("state after cooldown = %s, want half_open", cb.State())
	}
	d1, err := cb.Allow()
	if err != nil {
		t.Fatalf("half-open allow 1 err: %v", err)
	}
	d1(false)
	if cb.State() != httpx.StateOpen {
		t.Fatalf("state after half-open failure = %s, want open", cb.State())
	}

	// After second cooldown -> 2 probes succeed -> Closed.
	now = now.Add(10 * time.Second)
	p1, err := cb.Allow()
	if err != nil {
		t.Fatalf("half-open probe 1 err: %v", err)
	}
	p2, err := cb.Allow()
	if err != nil {
		t.Fatalf("half-open probe 2 err: %v", err)
	}
	// 3rd concurrent probe while 2 are in flight must be rejected.
	if _, err := cb.Allow(); !errors.Is(err, httpx.ErrCircuitOpen) {
		t.Fatalf("3rd probe err = %v, want ErrCircuitOpen", err)
	}
	p1(true)
	if cb.State() != httpx.StateHalfOpen {
		t.Fatalf("state after 1/2 probes = %s, want half_open", cb.State())
	}
	p2(true)
	if cb.State() != httpx.StateClosed {
		t.Fatalf("state after 2/2 probes = %s, want closed", cb.State())
	}

	mu.Lock()
	defer mu.Unlock()
	want := []string{
		"payment:closed->open",
		"payment:open->half_open",
		"payment:half_open->open",
		"payment:open->half_open",
		"payment:half_open->closed",
	}
	if len(transitions) != len(want) {
		t.Fatalf("transitions = %v, want %v", transitions, want)
	}
	for i := range want {
		if transitions[i] != want[i] {
			t.Errorf("transition[%d] = %q, want %q", i, transitions[i], want[i])
		}
	}
}

func TestCircuitBreakerTransport_ErrorClassificationAndFastFail(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	cb := httpx.NewCircuitBreaker(httpx.CircuitBreakerConfig{
		Name:             "assistant",
		FailureThreshold: 2,
		OpenTimeout:      5 * time.Second,
		Clock:            func() time.Time { return now },
	})

	var calls atomic.Int32
	var mu sync.Mutex
	nextStatus := http.StatusOK
	var nextErr error

	rt := httpx.NewCircuitBreakerTransport(fakeRoundTripper{
		fn: func(_ *http.Request) (*http.Response, error) {
			calls.Add(1)
			mu.Lock()
			st, e := nextStatus, nextErr
			mu.Unlock()
			if e != nil {
				return nil, e
			}
			rec := httptest.NewRecorder()
			rec.WriteHeader(st)
			return rec.Result(), nil
		},
	}, cb)

	req := httptest.NewRequest(http.MethodGet, "http://assistant/test", nil)

	// 4xx and context.Canceled must NOT trip the breaker.
	for _, code := range []int{http.StatusBadRequest, http.StatusUnauthorized, http.StatusNotFound, http.StatusConflict, http.StatusTooManyRequests} {
		mu.Lock()
		nextStatus = code
		mu.Unlock()
		resp, err := rt.RoundTrip(req)
		if err != nil {
			t.Fatalf("4xx roundtrip err: %v", err)
		}
		_ = resp.Body.Close()
	}
	mu.Lock()
	nextErr = context.Canceled
	mu.Unlock()
	if _, err := rt.RoundTrip(req); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
	if cb.State() != httpx.StateClosed {
		t.Fatalf("4xx/canceled tripped breaker: state = %s", cb.State())
	}

	// 1x 500 + 1x transport error trips the breaker.
	mu.Lock()
	nextErr = nil
	nextStatus = http.StatusInternalServerError
	mu.Unlock()
	resp, err := rt.RoundTrip(req)
	if err != nil {
		t.Fatalf("500 roundtrip err: %v", err)
	}
	_ = resp.Body.Close()

	mu.Lock()
	nextErr = errors.New("dial tcp: connection refused")
	mu.Unlock()
	if _, err := rt.RoundTrip(req); err == nil {
		t.Fatal("expected transport err")
	}
	if cb.State() != httpx.StateOpen {
		t.Fatalf("state = %s, want open", cb.State())
	}

	beforeOpen := calls.Load()
	if _, err := rt.RoundTrip(req); !errors.Is(err, httpx.ErrCircuitOpen) {
		t.Fatalf("expected ErrCircuitOpen, got %v", err)
	}
	if calls.Load() != beforeOpen {
		t.Fatalf("open breaker still called upstream: %d -> %d", beforeOpen, calls.Load())
	}
}

func TestCircuitBreaker_ConcurrentRace(t *testing.T) {
	cb := httpx.NewCircuitBreaker(httpx.CircuitBreakerConfig{
		Name:                "race",
		FailureThreshold:    4,
		OpenTimeout:         5 * time.Millisecond,
		HalfOpenMaxRequests: 2,
	})

	var wg sync.WaitGroup
	for i := range 64 {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for j := range 50 {
				done, err := cb.Allow()
				if err != nil {
					time.Sleep(time.Millisecond)
					continue
				}
				done((id+j)%3 != 0)
			}
		}(i)
	}
	wg.Wait()
}
