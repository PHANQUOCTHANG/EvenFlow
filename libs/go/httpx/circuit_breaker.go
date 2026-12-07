package httpx

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"time"
)

// CircuitState bieu dien trang thai cua circuit breaker.
type CircuitState int32

const (
	StateClosed CircuitState = iota
	StateOpen
	StateHalfOpen
)

func (s CircuitState) String() string {
	switch s {
	case StateClosed:
		return "closed"
	case StateOpen:
		return "open"
	case StateHalfOpen:
		return "half_open"
	default:
		return "unknown"
	}
}

// ErrCircuitOpen duoc tra ve khi mach dang mo va chan request goi toi upstream.
var ErrCircuitOpen = errors.New("circuit breaker is open")

// CircuitOpenError mang ten circuit va thoi gian con lai truoc khi thu lai.
type CircuitOpenError struct {
	Name       string
	RetryAfter time.Duration
}

func (e *CircuitOpenError) Error() string {
	return fmt.Sprintf("circuit breaker %q is open (retry after %s)", e.Name, e.RetryAfter.Round(time.Millisecond))
}

func (e *CircuitOpenError) Unwrap() error { return ErrCircuitOpen }

// CircuitBreakerConfig cau hinh nguong ngat mach va thoi gian hoi phuc.
type CircuitBreakerConfig struct {
	Name                string
	FailureThreshold    int
	OpenTimeout         time.Duration
	HalfOpenMaxRequests int
	Clock               func() time.Time
	OnStateChange       func(name string, from, to CircuitState)
}

func (c CircuitBreakerConfig) withDefaults() CircuitBreakerConfig {
	if c.FailureThreshold <= 0 {
		c.FailureThreshold = 5
	}
	if c.OpenTimeout <= 0 {
		c.OpenTimeout = 10 * time.Second
	}
	if c.HalfOpenMaxRequests <= 0 {
		c.HalfOpenMaxRequests = 2
	}
	if c.Clock == nil {
		c.Clock = time.Now
	}
	return c
}

// CircuitBreaker bao ve upstream khoi loi day chuyen theo mo hinh Closed / Open / HalfOpen.
type CircuitBreaker struct {
	cfg CircuitBreakerConfig

	mu                  sync.Mutex
	state               CircuitState
	gen                 uint64
	consecutiveFailures int
	openedAt            time.Time
	halfOpenInFlight    int
	halfOpenSuccesses   int
}

// NewCircuitBreaker tao CircuitBreaker voi cau hinh mac dinh an toan cho tham so chua dat.
func NewCircuitBreaker(cfg CircuitBreakerConfig) *CircuitBreaker {
	return &CircuitBreaker{
		cfg:   cfg.withDefaults(),
		state: StateClosed,
	}
}

// State tra ve trang thai hien tai cua mach.
func (b *CircuitBreaker) State() CircuitState {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.state == StateOpen && b.cfg.Clock().Sub(b.openedAt) >= b.cfg.OpenTimeout {
		return StateHalfOpen
	}
	return b.state
}

// Allow kiem tra xem request co duoc phep di qua khong.
// Ham done tra ve phai duoc goi dung mot lan sau khi thuc thi xong I/O.
func (b *CircuitBreaker) Allow() (func(success bool), error) {
	b.mu.Lock()
	now := b.cfg.Clock()

	switch b.state {
	case StateClosed:
		callGen := b.gen
		b.mu.Unlock()
		return b.makeDone(callGen), nil

	case StateOpen:
		elapsed := now.Sub(b.openedAt)
		if elapsed < b.cfg.OpenTimeout {
			rem := b.cfg.OpenTimeout - elapsed
			b.mu.Unlock()
			return nil, &CircuitOpenError{Name: b.cfg.Name, RetryAfter: rem}
		}
		from := b.state
		b.state = StateHalfOpen
		b.gen++
		b.halfOpenInFlight = 1
		b.halfOpenSuccesses = 0
		callGen := b.gen
		cb := b.cfg.OnStateChange
		b.mu.Unlock()
		if cb != nil {
			cb(b.cfg.Name, from, StateHalfOpen)
		}
		return b.makeDone(callGen), nil

	case StateHalfOpen:
		if b.halfOpenInFlight >= b.cfg.HalfOpenMaxRequests {
			b.mu.Unlock()
			return nil, &CircuitOpenError{Name: b.cfg.Name, RetryAfter: time.Second}
		}
		b.halfOpenInFlight++
		callGen := b.gen
		b.mu.Unlock()
		return b.makeDone(callGen), nil

	default:
		b.mu.Unlock()
		return nil, &CircuitOpenError{Name: b.cfg.Name, RetryAfter: b.cfg.OpenTimeout}
	}
}

func (b *CircuitBreaker) makeDone(callGen uint64) func(success bool) {
	var once sync.Once
	return func(success bool) {
		once.Do(func() {
			b.record(callGen, success)
		})
	}
}

func (b *CircuitBreaker) record(callGen uint64, success bool) {
	var notifyFrom, notifyTo CircuitState
	var changed bool

	b.mu.Lock()
	if callGen != b.gen {
		b.mu.Unlock()
		return
	}

	switch b.state {
	case StateClosed:
		if success {
			b.consecutiveFailures = 0
		} else {
			b.consecutiveFailures++
			if b.consecutiveFailures >= b.cfg.FailureThreshold {
				notifyFrom, notifyTo = StateClosed, StateOpen
				b.state = StateOpen
				b.openedAt = b.cfg.Clock()
				b.gen++
				changed = true
			}
		}

	case StateHalfOpen:
		if b.halfOpenInFlight > 0 {
			b.halfOpenInFlight--
		}
		if !success {
			notifyFrom, notifyTo = StateHalfOpen, StateOpen
			b.state = StateOpen
			b.openedAt = b.cfg.Clock()
			b.halfOpenInFlight = 0
			b.halfOpenSuccesses = 0
			b.gen++
			changed = true
		} else {
			b.halfOpenSuccesses++
			if b.halfOpenSuccesses >= b.cfg.HalfOpenMaxRequests {
				notifyFrom, notifyTo = StateHalfOpen, StateClosed
				b.state = StateClosed
				b.consecutiveFailures = 0
				b.halfOpenInFlight = 0
				b.halfOpenSuccesses = 0
				b.gen++
				changed = true
			}
		}
	}
	cb := b.cfg.OnStateChange
	b.mu.Unlock()

	if changed && cb != nil {
		cb(b.cfg.Name, notifyFrom, notifyTo)
	}
}

// DefaultShouldTrip quyet dinh loi nao tinh la su co cua upstream.
// Client tu ngat ket noi (context.Canceled) va loi nghiep vu 4xx khong duoc lam mo mach.
func DefaultShouldTrip(resp *http.Response, err error) bool {
	if err != nil {
		return !errors.Is(err, context.Canceled)
	}
	if resp != nil {
		return resp.StatusCode >= http.StatusInternalServerError
	}
	return false
}

// TransportOption tuy chinh CircuitBreakerTransport.
type TransportOption func(*circuitTransport)

// WithShouldTrip thay ham phan loai loi upstream.
func WithShouldTrip(fn func(*http.Response, error) bool) TransportOption {
	return func(t *circuitTransport) {
		if fn != nil {
			t.shouldTrip = fn
		}
	}
}

type circuitTransport struct {
	base       http.RoundTripper
	cb         *CircuitBreaker
	shouldTrip func(*http.Response, error) bool
}

// NewCircuitBreakerTransport boc base RoundTripper voi CircuitBreaker.
// Neu cb == nil, tra ve base (hoac http.DefaultTransport) ma khong boc them.
func NewCircuitBreakerTransport(base http.RoundTripper, cb *CircuitBreaker, opts ...TransportOption) http.RoundTripper {
	if base == nil {
		base = http.DefaultTransport
	}
	if cb == nil {
		return base
	}
	t := &circuitTransport{
		base:       base,
		cb:         cb,
		shouldTrip: DefaultShouldTrip,
	}
	for _, o := range opts {
		o(t)
	}
	return t
}

func (t *circuitTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	done, err := t.cb.Allow()
	if err != nil {
		return nil, err
	}
	completed := false
	defer func() {
		if !completed {
			done(false)
		}
	}()

	resp, rtErr := t.base.RoundTrip(req)
	tripped := t.shouldTrip(resp, rtErr)
	done(!tripped)
	completed = true
	return resp, rtErr
}
