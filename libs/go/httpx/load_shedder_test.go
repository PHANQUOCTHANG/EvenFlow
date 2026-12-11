package httpx_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/eventflow/eventflow/libs/go/httpx"
)

func TestLoadShedder_PriorityWatermarks(t *testing.T) {
	shedder := httpx.NewLoadShedder(httpx.ShedConfig{
		MaxInFlight: 10,
		Thresholds: map[httpx.Priority]float64{
			httpx.PriorityLow:    0.50, // sheds at >= 5
			httpx.PriorityNormal: 0.70, // sheds at >= 7
			httpx.PriorityHigh:   0.90, // sheds at >= 9
		},
		RetryAfterSeconds: 3,
	})

	// Hold 5 requests -> inFlight = 5 (50%): Low must shed, Normal/High/Critical pass.
	var releases []func(bool)
	for range 5 {
		rel, ok, _ := shedder.Acquire(httpx.PriorityHigh, false)
		if !ok {
			t.Fatal("failed acquiring initial high priority")
		}
		releases = append(releases, rel)
	}

	if _, ok, retry := shedder.Acquire(httpx.PriorityLow, false); ok || retry != 6 {
		t.Fatalf("low at 50%%: ok=%v retry=%d, want false / 6", ok, retry)
	}
	for _, p := range []httpx.Priority{httpx.PriorityNormal, httpx.PriorityHigh, httpx.PriorityCritical} {
		rel, ok, _ := shedder.Acquire(p, false)
		if !ok {
			t.Fatalf("%s at 50%% should be allowed", p)
		}
		rel(true)
	}

	// Push to 7 in-flight (70%): Normal also sheds, High & Critical pass.
	for range 2 {
		rel, ok, _ := shedder.Acquire(httpx.PriorityHigh, false)
		if !ok {
			t.Fatal("failed pushing to 70%")
		}
		releases = append(releases, rel)
	}
	if _, ok, retry := shedder.Acquire(httpx.PriorityNormal, false); ok || retry != 3 {
		t.Fatalf("normal at 70%%: ok=%v retry=%d, want false / 3", ok, retry)
	}

	// Push to 10 in-flight (100%): High sheds, Critical STILL passes.
	for range 3 {
		rel, ok, _ := shedder.Acquire(httpx.PriorityCritical, false)
		if !ok {
			t.Fatal("critical must always pass")
		}
		releases = append(releases, rel)
	}
	if _, ok, retry := shedder.Acquire(httpx.PriorityHigh, false); ok || retry != 2 {
		t.Fatalf("high at 100%%: ok=%v retry=%d, want false / 2", ok, retry)
	}
	critRel, ok, _ := shedder.Acquire(httpx.PriorityCritical, false)
	if !ok {
		t.Fatal("critical must never be shed even at 100% capacity")
	}
	critRel(true)

	for _, rel := range releases {
		rel(true)
	}
	if got := shedder.InFlight(); got != 0 {
		t.Fatalf("inFlight after release = %d, want 0", got)
	}
}

func TestLoadShedder_AdaptiveLatencySignalAndDecay(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	shedder := httpx.NewLoadShedder(httpx.ShedConfig{
		MaxInFlight:     1000,
		OverloadLatency: 200 * time.Millisecond,
		Clock:           func() time.Time { return now },
	})

	// Failed sample (recordLatency=false) must NOT trigger latency shedding.
	relFail, ok, _ := shedder.Acquire(httpx.PriorityNormal, false)
	if !ok {
		t.Fatal("initial acquire failed")
	}
	now = now.Add(500 * time.Millisecond)
	relFail(false)
	if relLow, ok, _ := shedder.Acquire(httpx.PriorityLow, false); !ok {
		t.Fatal("failed sample should not trigger latency shedding")
	} else {
		relLow(true)
	}

	// Record a slow healthy sample >= OverloadLatency -> EWMA becomes 250ms -> sheds Low.
	rel, ok, _ := shedder.Acquire(httpx.PriorityNormal, false)
	if !ok {
		t.Fatal("acquire failed")
	}
	now = now.Add(250 * time.Millisecond)
	rel(true)

	if _, ok, _ := shedder.Acquire(httpx.PriorityLow, false); ok {
		t.Fatal("expected PriorityLow to be shed when EWMA latency exceeds OverloadLatency")
	}
	if relCrit, ok, _ := shedder.Acquire(httpx.PriorityCritical, false); !ok {
		t.Fatal("expected PriorityCritical to pass under high latency")
	} else {
		relCrit(false)
	}

	// Idle decay: after 10s without slow samples, EWMA decays below threshold and Low recovers.
	now = now.Add(10 * time.Second)
	if relLow, ok, _ := shedder.Acquire(httpx.PriorityLow, false); !ok {
		t.Fatalf("expected PriorityLow to recover after latency decay (ewma=%s)", shedder.EWMALatency())
	} else {
		relLow(true)
	}
}

func TestLoadShedder_MiddlewareRFC7807AndSSEFlusher(t *testing.T) {
	shedder := httpx.NewLoadShedder(httpx.ShedConfig{
		MaxInFlight:       2,
		RetryAfterSeconds: 4,
	})

	// Occupy 1 slot (50%): Low sheds with 503 + Retry-After + RFC7807.
	held, ok, _ := shedder.Acquire(httpx.PriorityHigh, false)
	if !ok {
		t.Fatal("acquire failed")
	}
	defer held(true)

	var flushed bool
	h := shedder.Middleware(func(r *http.Request) (httpx.Priority, bool) {
		if r.URL.Path == "/stream" {
			return httpx.PriorityHigh, true
		}
		if r.URL.Path == "/public" {
			return httpx.PriorityLow, false
		}
		return httpx.PriorityCritical, false
	})(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/stream" {
			f, ok := w.(http.Flusher)
			if !ok {
				t.Fatal("Flusher lost through LoadShedder middleware")
			}
			f.Flush()
			flushed = true
		}
		w.WriteHeader(http.StatusOK)
	}))

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/public", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", rec.Code)
	}
	if rec.Header().Get("Retry-After") != "8" {
		t.Fatalf("Retry-After = %q, want 8", rec.Header().Get("Retry-After"))
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/problem+json" {
		t.Fatalf("Content-Type = %q", ct)
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body["type"] != httpx.ProblemOverloaded {
		t.Fatalf("type = %v, want %s", body["type"], httpx.ProblemOverloaded)
	}

	// Stream passes and preserves Flusher, and does not count as short-lived in-flight.
	recStream := httptest.NewRecorder()
	h.ServeHTTP(recStream, httptest.NewRequest(http.MethodGet, "/stream", nil))
	if recStream.Code != http.StatusOK || !flushed {
		t.Fatalf("stream failed: code=%d flushed=%v", recStream.Code, flushed)
	}
	if shedder.InFlight() != 1 {
		t.Fatalf("stream inflated inFlight: got %d, want 1", shedder.InFlight())
	}
}

func TestLoadShedder_ConcurrentRace(t *testing.T) {
	shedder := httpx.NewLoadShedder(httpx.ShedConfig{MaxInFlight: 20})
	var wg sync.WaitGroup
	for i := range 80 {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			p := httpx.Priority(id % 4)
			rel, ok, _ := shedder.Acquire(p, false)
			if ok {
				time.Sleep(time.Microsecond * 50)
				rel(true)
			}
		}(i)
	}
	wg.Wait()
	if got := shedder.InFlight(); got != 0 {
		t.Fatalf("inFlight leaked: %d", got)
	}
}
