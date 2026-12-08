package proxy_test

import (
	"bufio"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/eventflow/eventflow/libs/go/httpx"
	"github.com/eventflow/eventflow/services/gateway/internal/config"
	"github.com/eventflow/eventflow/services/gateway/internal/proxy"
)

func TestRoutes_PriorityClassification(t *testing.T) {
	byPattern := map[string]proxy.Route{}
	for _, rt := range proxy.Routes() {
		byPattern[rt.Pattern] = rt
		if rt.Access == proxy.Blocked {
			continue
		}
		if rt.Priority < httpx.PriorityLow || rt.Priority > httpx.PriorityCritical {
			t.Errorf("route %q has invalid priority %d", rt.Pattern, rt.Priority)
		}
	}

	for _, crit := range []string{"GET /v1/events/{eventID}/queue/status", "/v1/payments/webhook/"} {
		if got := byPattern[crit].Priority; got != httpx.PriorityCritical {
			t.Errorf("route %q priority = %s, want critical", crit, got)
		}
	}
	for _, low := range []string{
		"GET /api/v1/events/public",
		"GET /api/v1/events/{id}",
		"GET /v1/events/{eventID}/availability",
		"/v1/events/{eventID}/assistant/",
		"/v1/assistant/",
	} {
		if got := byPattern[low].Priority; got != httpx.PriorityLow {
			t.Errorf("route %q priority = %s, want low", low, got)
		}
	}
	if !byPattern["GET /v1/events/{eventID}/queue/stream"].IsStream {
		t.Error("queue/stream must have IsStream=true")
	}
}

func TestGateway_LoadShedding_ProtectsCriticalFlows(t *testing.T) {
	gate := make(chan struct{})
	entered := make(chan struct{}, 10)
	slowTicketing := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		entered <- struct{}{}
		<-gate
		w.WriteHeader(http.StatusOK)
	}))
	defer slowTicketing.Close()

	f := newFixture(t, func(c *config.Config) {
		c.Upstreams[config.Ticketing], _ = url.Parse(slowTicketing.URL)
		c.Shed = config.ShedConfig{
			Enabled:           true,
			MaxInFlight:       4,
			LowRatio:          0.50, // sheds at >= 2
			NormalRatio:       0.75, // sheds at >= 3
			HighRatio:         0.95, // sheds at >= 4
			RetryAfterSeconds: 3,
		}
	})

	buyer := token(t, buyerID, "buyer", f.now)

	// Hold 3 concurrent High requests (75% of MaxInFlight=4).
	var wg sync.WaitGroup
	for range 3 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			resp := f.do(t, http.MethodPost, "/v1/events/e1/holds", buyer, nil, "{}")
			_ = resp.Body.Close()
		}()
	}
	for range 3 {
		<-entered
	}

	// Low priority endpoints (events/public, assistant) must shed with 503 + Retry-After.
	for _, tc := range []struct {
		method, path string
	}{
		{http.MethodGet, "/api/v1/events/public"},
		{http.MethodPost, "/v1/events/e1/assistant/messages"},
	} {
		resp := f.do(t, tc.method, tc.path, "", nil, "{}")
		if resp.StatusCode != http.StatusServiceUnavailable {
			t.Fatalf("%s %s status = %d, want 503", tc.method, tc.path, resp.StatusCode)
		}
		if resp.Header.Get("Retry-After") == "" {
			t.Fatalf("%s %s missing Retry-After", tc.method, tc.path)
		}
		if got := problemType(t, resp); got != httpx.ProblemOverloaded {
			t.Fatalf("%s %s problem type = %q, want %q", tc.method, tc.path, got, httpx.ProblemOverloaded)
		}
	}

	// Normal priority endpoint (create event) also sheds at 75%.
	if resp := f.do(t, http.MethodPost, "/api/v1/events", buyer, nil, "{}"); resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("normal priority at 75%% status = %d, want 503", resp.StatusCode)
	}

	// AC-1: Critical endpoints (queue/status and payment/webhook) MUST still work!
	if resp := f.do(t, http.MethodGet, "/v1/events/e1/queue/status", buyer, nil, ""); resp.StatusCode != http.StatusOK {
		t.Fatalf("queue/status shed under overload: %d", resp.StatusCode)
	}
	if resp := f.do(t, http.MethodPost, "/v1/payments/webhook/vnpay", "", nil, "{}"); resp.StatusCode != http.StatusOK {
		t.Fatalf("payment/webhook shed under overload: %d", resp.StatusCode)
	}

	// Release slow requests -> Low priority recovers immediately.
	close(gate)
	wg.Wait()
	if resp := f.do(t, http.MethodGet, "/api/v1/events/public", "", nil, ""); resp.StatusCode != http.StatusOK {
		t.Fatalf("public endpoint did not recover after load dropped: %d", resp.StatusCode)
	}
}

func TestGateway_LoadShedding_SSEStreamsDoNotStarveShortRequests(t *testing.T) {
	release := make(chan struct{})
	sse := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, "data: ok\n\n")
		w.(http.Flusher).Flush()
		<-release
	}))
	defer sse.Close()
	defer close(release)

	f := newFixture(t, func(c *config.Config) {
		c.Upstreams[config.Waitingroom], _ = url.Parse(sse.URL)
		c.Shed = config.ShedConfig{
			Enabled:           true,
			MaxInFlight:       2,
			LowRatio:          0.50,
			NormalRatio:       0.75,
			HighRatio:         0.95,
			RetryAfterSeconds: 2,
		}
	})

	buyer := token(t, buyerID, "buyer", f.now)

	// Open 3 long-lived SSE streams (> MaxInFlight=2).
	for range 3 {
		req, _ := http.NewRequest(http.MethodGet, f.gw.URL+"/v1/events/e1/queue/stream", nil)
		req.Header.Set("Authorization", "Bearer "+buyer)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = resp.Body.Close() })
		if _, err := bufio.NewReader(resp.Body).ReadString('\n'); err != nil {
			t.Fatal(err)
		}
	}

	// Low priority endpoint must still succeed because streams do not inflate short-request inFlight.
	if resp := f.do(t, http.MethodGet, "/api/v1/events/public", "", nil, ""); resp.StatusCode != http.StatusOK {
		t.Fatalf("public endpoint shed by idle SSE streams: %d", resp.StatusCode)
	}
}

func TestGateway_CircuitBreaker_IsolatesFailingServiceAndRecovers(t *testing.T) {
	var assistantFail atomic.Bool
	var assistantCalls atomic.Int32
	assistantFail.Store(true)

	assistantSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		assistantCalls.Add(1)
		if assistantFail.Load() {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer assistantSrv.Close()

	f := newFixture(t, func(c *config.Config) {
		c.Upstreams[config.Assistant], _ = url.Parse(assistantSrv.URL)
		c.CircuitBreaker = config.CircuitBreakerConfig{
			Enabled:             true,
			FailureThreshold:    2,
			OpenTimeout:         10 * time.Second,
			HalfOpenMaxRequests: 1,
		}
	})

	// 2 failures trip assistant circuit breaker.
	for range 2 {
		resp := f.do(t, http.MethodPost, "/v1/events/e1/assistant/messages", "", nil, "{}")
		if resp.StatusCode != http.StatusInternalServerError {
			t.Fatalf("expected 500 from failing upstream, got %d", resp.StatusCode)
		}
	}
	if assistantCalls.Load() != 2 {
		t.Fatalf("assistantCalls = %d, want 2", assistantCalls.Load())
	}

	// 3rd call must fail fast at gateway (503 + Retry-After) without hitting assistant.
	resp := f.do(t, http.MethodPost, "/v1/events/e1/assistant/messages", "", nil, "{}")
	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("open circuit status = %d, want 503", resp.StatusCode)
	}
	if resp.Header.Get("Retry-After") != "10" {
		t.Fatalf("Retry-After = %q, want 10", resp.Header.Get("Retry-After"))
	}
	if got := problemType(t, resp); got != proxy.ProblemUpstream {
		t.Fatalf("problem type = %q, want %q", got, proxy.ProblemUpstream)
	}
	if assistantCalls.Load() != 2 {
		t.Fatalf("open circuit still hit assistant upstream: calls=%d", assistantCalls.Load())
	}

	// AC-3: Other services remain completely unaffected.
	buyer := token(t, buyerID, "buyer", f.now)
	if r := f.do(t, http.MethodGet, "/v1/events/e1/queue/status", buyer, nil, ""); r.StatusCode != http.StatusOK {
		t.Fatalf("waitingroom affected by assistant outage: %d", r.StatusCode)
	}
	if r := f.do(t, http.MethodPost, "/v1/events/e1/holds", buyer, nil, "{}"); r.StatusCode != http.StatusOK {
		t.Fatalf("ticketing affected by assistant outage: %d", r.StatusCode)
	}
	if r := f.do(t, http.MethodPost, "/v1/payments/webhook/vnpay", "", nil, "{}"); r.StatusCode != http.StatusOK {
		t.Fatalf("payment affected by assistant outage: %d", r.StatusCode)
	}

	// Advance clock past OpenTimeout and heal assistant -> circuit recovers to Closed.
	assistantFail.Store(false)
	f.now = f.now.Add(10 * time.Second)
	if r := f.do(t, http.MethodPost, "/v1/events/e1/assistant/messages", "", nil, "{}"); r.StatusCode != http.StatusOK {
		t.Fatalf("half-open recovery probe failed: %d", r.StatusCode)
	}
	if r := f.do(t, http.MethodPost, "/v1/events/e1/assistant/messages", "", nil, "{}"); r.StatusCode != http.StatusOK {
		t.Fatalf("closed circuit call failed: %d", r.StatusCode)
	}
}

func TestGateway_CircuitBreaker_4xxAndClientCancelDoNotTrip(t *testing.T) {
	var returnCode atomic.Int32
	returnCode.Store(http.StatusNotFound)
	started := make(chan struct{}, 1)
	release := make(chan struct{})
	defer close(release)

	eventSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/events/slow" {
			started <- struct{}{}
			select {
			case <-release:
			case <-r.Context().Done():
			}
			return
		}
		w.WriteHeader(int(returnCode.Load()))
	}))
	defer eventSrv.Close()

	f := newFixture(t, func(c *config.Config) {
		c.Upstreams[config.Event], _ = url.Parse(eventSrv.URL)
		c.CircuitBreaker = config.CircuitBreakerConfig{
			Enabled:             true,
			FailureThreshold:    2,
			OpenTimeout:         10 * time.Second,
			HalfOpenMaxRequests: 1,
		}
	})

	// 4xx must not trip breaker even if repeated >= FailureThreshold.
	for range 4 {
		if r := f.do(t, http.MethodGet, "/api/v1/events/missing", "", nil, ""); r.StatusCode != http.StatusNotFound {
			t.Fatalf("expected 404, got %d", r.StatusCode)
		}
	}

	// Client cancel must not trip breaker.
	for range 2 {
		ctx, cancel := context.WithCancel(context.Background())
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, f.gw.URL+"/api/v1/events/slow", nil)
		done := make(chan struct{})
		go func() {
			defer close(done)
			resp, err := http.DefaultClient.Do(req)
			if err == nil {
				_ = resp.Body.Close()
			}
		}()
		<-started
		cancel()
		<-done
	}

	// Event service still reachable when returning 200.
	returnCode.Store(http.StatusOK)
	if r := f.do(t, http.MethodGet, "/api/v1/events/public", "", nil, ""); r.StatusCode != http.StatusOK {
		t.Fatalf("4xx/cancel tripped breaker: status=%d", r.StatusCode)
	}
}

func TestGateway_FailingSlowUpstreamDoesNotTriggerGlobalLoadShedding(t *testing.T) {
	assistantSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer assistantSrv.Close()

	f := newFixture(t, func(c *config.Config) {
		c.Upstreams[config.Assistant], _ = url.Parse(assistantSrv.URL)
		c.Shed = config.ShedConfig{
			Enabled:           true,
			MaxInFlight:       100,
			LowRatio:          0.50,
			NormalRatio:       0.75,
			HighRatio:         0.95,
			OverloadLatency:   time.Nanosecond, // any recorded latency would immediately trigger Low shedding
			RetryAfterSeconds: 2,
		}
		c.CircuitBreaker = config.CircuitBreakerConfig{
			Enabled:             true,
			FailureThreshold:    2,
			OpenTimeout:         10 * time.Second,
			HalfOpenMaxRequests: 1,
		}
	})

	// 2x 502 from assistant trips assistant circuit breaker, then 3rd fails fast with 503 Retry-After=10.
	for range 2 {
		if r := f.do(t, http.MethodPost, "/v1/events/e1/assistant/messages", "", nil, "{}"); r.StatusCode != http.StatusBadGateway {
			t.Fatalf("expected 502, got %d", r.StatusCode)
		}
	}
	resp := f.do(t, http.MethodPost, "/v1/events/e1/assistant/messages", "", nil, "{}")
	if resp.StatusCode != http.StatusServiceUnavailable || resp.Header.Get("Retry-After") != "10" {
		t.Fatalf("expected 503 Retry-After=10 from circuit breaker, got %d Retry-After=%q", resp.StatusCode, resp.Header.Get("Retry-After"))
	}

	// Unrelated Low-priority endpoint on event service MUST NOT be shed by assistant's 502/503s!
	if r := f.do(t, http.MethodGet, "/api/v1/events/public", "", nil, ""); r.StatusCode != http.StatusOK {
		t.Fatalf("healthy event service was shed due to assistant outage: status=%d", r.StatusCode)
	}
}
