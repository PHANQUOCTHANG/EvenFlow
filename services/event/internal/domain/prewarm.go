package domain

import (
	"sort"
	"time"

	"github.com/google/uuid"
)

const (
	// DefaultPrewarmLead la khoang truoc T0 de CronJob scale pod len muc dinh (EV-192 / BR-E2).
	DefaultPrewarmLead = 30 * time.Minute
	// DefaultPrewarmHold giu muc dinh qua T0 truoc khi tra ve minReplicas co ban cho HPA tu thu nho.
	DefaultPrewarmHold = 15 * time.Minute
)

// PrewarmEventCandidate mo ta mot su kien sap mo ban hoac vua mo ban can xem xet pre-warm.
type PrewarmEventCandidate struct {
	ID          uuid.UUID   `json:"id"`
	Title       string      `json:"title"`
	Status      EventStatus `json:"status"`
	SaleStartAt time.Time   `json:"sale_start_at"`
	TotalQuota  int         `json:"total_quota"`
}

// PrewarmEventWindow la cua so thoi gian pre-warm cua mot su kien cu the.
type PrewarmEventWindow struct {
	ID          uuid.UUID   `json:"id"`
	Title       string      `json:"title"`
	Status      EventStatus `json:"status"`
	SaleStartAt time.Time   `json:"sale_start_at"`
	PrewarmAt   time.Time   `json:"prewarm_at"`
	HoldUntil   time.Time   `json:"hold_until"`
	TotalQuota  int         `json:"total_quota"`
	Active      bool        `json:"active"`
}

// PrewarmTargetReplicas khai bao bien minReplicas co ban va muc dinh khi pre-warm cho mot HPA.
type PrewarmTargetReplicas struct {
	BaseMin int32 `json:"base_min"`
	PeakMin int32 `json:"peak_min"`
}

// PrewarmTargetPlan la ket qua tinh muc minReplicas mong muon cho mot HPA cu the.
type PrewarmTargetPlan struct {
	Name               string `json:"name"`
	DesiredMinReplicas int32  `json:"desired_min_replicas"`
	BaseMinReplicas    int32  `json:"base_min_replicas"`
	PeakMinReplicas    int32  `json:"peak_min_replicas"`
}

// PrewarmPlan tong hop lich pre-warm tai thoi diem hien tai de CronJob doi chieu len Kubernetes HPA.
type PrewarmPlan struct {
	GeneratedAt    time.Time                    `json:"generated_at"`
	PrewarmActive  bool                         `json:"prewarm_active"`
	LeadSeconds    int64                        `json:"lead_seconds"`
	HoldSeconds    int64                        `json:"hold_seconds"`
	NextWindowAt   *time.Time                   `json:"next_window_at,omitempty"`
	ActiveEvents   []PrewarmEventWindow         `json:"active_events"`
	UpcomingEvents []PrewarmEventWindow         `json:"upcoming_events"`
	Targets        map[string]PrewarmTargetPlan `json:"targets"`
}

// DefaultPrewarmTargets khop voi `minReplicas` va `maxReplicas` cua cac HPA chiu tai T0 trong deploy/k8s/base/.
func DefaultPrewarmTargets() map[string]PrewarmTargetReplicas {
	return map[string]PrewarmTargetReplicas{
		"eventflow-gateway":     {BaseMin: 2, PeakMin: 10},
		"eventflow-waitingroom": {BaseMin: 2, PeakMin: 10},
		"eventflow-ticketing":   {BaseMin: 2, PeakMin: 10},
		"eventflow-ai-worker":   {BaseMin: 2, PeakMin: 6},
		"eventflow-web":         {BaseMin: 2, PeakMin: 6},
	}
}

// BuildPrewarmPlan tinh trang thai pre-warm tai `now` tu danh sach su kien SCHEDULED/vua mo ban.
// Cua so kich hoat nam trong [sale_start_at - lead, sale_start_at + hold]. Sau hold, HPA quay lai
// baseline va tu scale-down theo stabilizationWindowSeconds (EV-192).
func BuildPrewarmPlan(
	now time.Time,
	lead, hold time.Duration,
	candidates []PrewarmEventCandidate,
	targets map[string]PrewarmTargetReplicas,
) PrewarmPlan {
	nowUTC := now.UTC()
	if lead <= 0 {
		lead = DefaultPrewarmLead
	}
	if hold < 0 {
		hold = DefaultPrewarmHold
	}
	if len(targets) == 0 {
		targets = DefaultPrewarmTargets()
	}

	active := make([]PrewarmEventWindow, 0)
	upcoming := make([]PrewarmEventWindow, 0)

	for _, c := range candidates {
		if !isPrewarmEligibleStatus(c.Status) || c.SaleStartAt.IsZero() {
			continue
		}
		t0 := c.SaleStartAt.UTC()
		prewarmAt := t0.Add(-lead)
		holdUntil := t0.Add(hold)

		// Cua so da ket thuc: nhuong quyen thu nho lai cho HPA.
		if nowUTC.After(holdUntil) {
			continue
		}

		win := PrewarmEventWindow{
			ID:          c.ID,
			Title:       c.Title,
			Status:      c.Status,
			SaleStartAt: t0,
			PrewarmAt:   prewarmAt,
			HoldUntil:   holdUntil,
			TotalQuota:  c.TotalQuota,
		}
		if !nowUTC.Before(prewarmAt) {
			win.Active = true
			active = append(active, win)
		} else {
			upcoming = append(upcoming, win)
		}
	}

	sortWindows(active)
	sortWindows(upcoming)

	var nextWindow *time.Time
	if len(upcoming) > 0 {
		ts := upcoming[0].PrewarmAt
		nextWindow = &ts
	}

	isActive := len(active) > 0
	targetPlans := make(map[string]PrewarmTargetPlan, len(targets))
	for name, bounds := range targets {
		baseMin := maxInt32(bounds.BaseMin, 1)
		peakMin := maxInt32(bounds.PeakMin, baseMin)
		desired := baseMin
		if isActive {
			desired = peakMin
		}
		targetPlans[name] = PrewarmTargetPlan{
			Name:               name,
			DesiredMinReplicas: desired,
			BaseMinReplicas:    baseMin,
			PeakMinReplicas:    peakMin,
		}
	}

	return PrewarmPlan{
		GeneratedAt:    nowUTC,
		PrewarmActive:  isActive,
		LeadSeconds:    int64(lead.Seconds()),
		HoldSeconds:    int64(hold.Seconds()),
		NextWindowAt:   nextWindow,
		ActiveEvents:   active,
		UpcomingEvents: upcoming,
		Targets:        targetPlans,
	}
}

func isPrewarmEligibleStatus(status EventStatus) bool {
	return status == StatusScheduled || status == StatusOnSale || status == StatusSoldOut
}

func sortWindows(ws []PrewarmEventWindow) {
	sort.Slice(ws, func(i, j int) bool {
		if !ws[i].SaleStartAt.Equal(ws[j].SaleStartAt) {
			return ws[i].SaleStartAt.Before(ws[j].SaleStartAt)
		}
		return ws[i].ID.String() < ws[j].ID.String()
	})
}

func maxInt32(a, b int32) int32 {
	if a > b {
		return a
	}
	return b
}
