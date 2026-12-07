package httpx

import (
	"maps"
	"math"
	"net/http"
	"strconv"
	"sync"
	"time"
)

// Priority xac dinh muc uu tien khi he thong qua tai (EV-193).
// Muc cang cao cang duoc giu lai khi load shedding kich hoat.
type Priority int

const (
	PriorityLow Priority = iota
	PriorityNormal
	PriorityHigh
	PriorityCritical
)

func (p Priority) String() string {
	switch p {
	case PriorityLow:
		return "low"
	case PriorityNormal:
		return "normal"
	case PriorityHigh:
		return "high"
	case PriorityCritical:
		return "critical"
	default:
		return "unknown"
	}
}

// ProblemOverloaded la type RFC 7807 khi request bi tu choi do qua tai.
const ProblemOverloaded = "/problems/overloaded"

// ShedConfig cau hinh load shedding theo muc uu tien.
type ShedConfig struct {
	MaxInFlight       int
	Thresholds        map[Priority]float64
	OverloadLatency   time.Duration
	RetryAfterSeconds int
	Clock             func() time.Time
	OnDecision        func(p Priority, allowed bool, inFlight int)
}

func defaultThresholds() map[Priority]float64 {
	return map[Priority]float64{
		PriorityLow:    0.50,
		PriorityNormal: 0.75,
		PriorityHigh:   0.95,
	}
}

func (c ShedConfig) withDefaults() ShedConfig {
	if c.MaxInFlight <= 0 {
		c.MaxInFlight = 2000
	}
	th := defaultThresholds()
	if c.Thresholds != nil {
		maps.Copy(th, c.Thresholds)
	}
	c.Thresholds = th
	if c.RetryAfterSeconds <= 0 {
		c.RetryAfterSeconds = 2
	}
	if c.Clock == nil {
		c.Clock = time.Now
	}
	return c
}

// LoadShedder kiem soat tai dong thoi va do tre de bao ve luong uu tien cao (queue/status, payment/webhook).
type LoadShedder struct {
	cfg ShedConfig

	mu           sync.Mutex
	inFlight     int
	ewmaNS       float64
	lastSampleAt time.Time
}

// NewLoadShedder tao LoadShedder voi cau hinh mac dinh an toan.
func NewLoadShedder(cfg ShedConfig) *LoadShedder {
	return &LoadShedder{cfg: cfg.withDefaults()}
}

// InFlight tra ve so request ngan han dang xu ly hien tai.
func (s *LoadShedder) InFlight() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.inFlight
}

// EWMALatency tra ve do tre trung binh truot hien tai (da tinh suy giam theo thoi gian).
func (s *LoadShedder) EWMALatency() time.Duration {
	now := s.cfg.Clock()
	s.mu.Lock()
	defer s.mu.Unlock()
	return time.Duration(s.decayedEWMA(now))
}

// Acquire xin quyen thuc thi request voi muc uu tien p.
// Voi ket noi stream dai han (isStream=true, vd SSE), Acquire khong cong vao bo dem in-flight
// ngan han de tranh lam kich hoat shed nham cho cac request thuong.
// Luon tra ve allowed=true cho PriorityCritical.
// Tham so recordLatency o ham release: truyen false khi upstream loi 502/503/504 de su co cua
// mot service khong lam hong tin hieu tai toan cuc cho cac service khac.
func (s *LoadShedder) Acquire(p Priority, isStream bool) (release func(recordLatency bool), allowed bool, retryAfter int) {
	start := s.cfg.Clock()

	s.mu.Lock()
	load := s.effectiveLoadLocked(start)
	threshold, hasThreshold := s.cfg.Thresholds[p]
	if p != PriorityCritical && hasThreshold && load >= threshold {
		cur := s.inFlight
		cb := s.cfg.OnDecision
		s.mu.Unlock()
		if cb != nil {
			cb(p, false, cur)
		}
		return nil, false, s.retryAfterFor(p)
	}

	if !isStream {
		s.inFlight++
	}
	cur := s.inFlight
	cb := s.cfg.OnDecision
	s.mu.Unlock()

	if cb != nil {
		cb(p, true, cur)
	}

	var once sync.Once
	return func(recordLatency bool) {
		once.Do(func() {
			if isStream {
				return
			}
			now := s.cfg.Clock()
			s.release(now, now.Sub(start), recordLatency)
		})
	}, true, 0
}

func (s *LoadShedder) decayedEWMA(now time.Time) float64 {
	if s.ewmaNS <= 0 || s.lastSampleAt.IsZero() {
		return s.ewmaNS
	}
	idle := now.Sub(s.lastSampleAt)
	if idle <= 0 {
		return s.ewmaNS
	}
	// Hang so thoi gian suy giam 5s: khi het tai hoac khong co mau moi, tin hieu tre tu ha ve 0
	// thay vi mac ket vinh vien.
	const decayTauSeconds = 5.0
	return s.ewmaNS * math.Exp(-idle.Seconds()/decayTauSeconds)
}

func (s *LoadShedder) effectiveLoadLocked(now time.Time) float64 {
	concLoad := float64(s.inFlight) / float64(s.cfg.MaxInFlight)
	if s.cfg.OverloadLatency <= 0 {
		return concLoad
	}
	ewma := s.decayedEWMA(now)
	if ewma <= 0 {
		return concLoad
	}
	threshNS := float64(s.cfg.OverloadLatency)
	if ewma < threshNS {
		return concLoad
	}
	// Khi EWMA latency cham nguong OverloadLatency -> ap luc toi thieu 0.50 (bat dau shed Low);
	// tang tuyen tinh toi 1.0 khi dat 2x OverloadLatency.
	latLoad := 0.50 * (ewma / threshNS)
	if latLoad > 1.0 {
		latLoad = 1.0
	}
	if latLoad > concLoad {
		return latLoad
	}
	return concLoad
}

func (s *LoadShedder) release(now time.Time, elapsed time.Duration, recordLatency bool) {
	const alpha = 0.2
	s.mu.Lock()
	if s.inFlight > 0 {
		s.inFlight--
	}
	if recordLatency && elapsed >= 0 {
		cur := s.decayedEWMA(now)
		sample := float64(elapsed)
		if cur <= 0 {
			s.ewmaNS = sample
		} else {
			s.ewmaNS = alpha*sample + (1-alpha)*cur
		}
		s.lastSampleAt = now
	}
	s.mu.Unlock()
}

func (s *LoadShedder) retryAfterFor(p Priority) int {
	base := s.cfg.RetryAfterSeconds
	switch p {
	case PriorityLow:
		return base * 2
	case PriorityNormal:
		return base
	default:
		if base > 1 {
			return base - 1
		}
		return 1
	}
}

// Middleware tra ve httpx.Middleware ap dung load shedding dua tren ham phan loai route.
// Dung Track(w) de giu nguyen http.Flusher cho SSE va khong tinh latency khi tra 502/503/504.
func (s *LoadShedder) Middleware(classify func(*http.Request) (Priority, bool)) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			p, isStream := PriorityNormal, false
			if classify != nil {
				p, isStream = classify(r)
			}
			release, ok, retryAfter := s.Acquire(p, isStream)
			if !ok {
				w.Header().Set("Retry-After", strconv.Itoa(retryAfter))
				WriteProblemType(w, http.StatusServiceUnavailable, ProblemOverloaded, "he thong dang qua tai, vui long thu lai sau")
				return
			}
			sw := Track(w)
			defer func() {
				release(sw.StatusCode() < http.StatusBadGateway)
			}()
			next.ServeHTTP(sw, r)
		})
	}
}
