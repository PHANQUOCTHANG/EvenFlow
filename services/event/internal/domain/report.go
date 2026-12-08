package domain

import (
	"encoding/json"
	"math"
	"time"

	"github.com/google/uuid"
)

// TierReportMetric so lieu thuong mai cua tung hang ve.
type TierReportMetric struct {
	TicketTypeID    uuid.UUID `json:"ticket_type_id"`
	Name            string    `json:"name"`
	PriceCents      int64     `json:"price_cents"`
	Currency        string    `json:"currency"`
	Quota           int       `json:"quota"`
	Sold            int       `json:"sold"`
	Remaining       int       `json:"remaining"`
	FillRatePercent float64   `json:"fill_rate_percent"`
	RevenueCents    int64     `json:"revenue_cents"`
}

// CommerceMetrics phan 1: Thuong mai (doanh thu, ti le ban, thoi gian ban het, AOV).
type CommerceMetrics struct {
	GrossRevenueCents       int64              `json:"gross_revenue_cents"`
	Currency                string             `json:"currency"`
	PaidOrders              int                `json:"paid_orders"`
	TotalTicketsQuota       int                `json:"total_tickets_quota"`
	TicketsSold             int                `json:"tickets_sold"`
	OverallFillRatePercent  float64            `json:"overall_fill_rate_percent"`
	AverageOrderValueCents  int64              `json:"average_order_value_cents"`
	SellOutSeconds          *int64             `json:"sell_out_seconds,omitempty"`
	Tiers                   []TierReportMetric `json:"tiers"`
}

// FunnelMetrics phan 2: Pheu chuyen doi lobby -> admitted -> hold -> paid -> issued va diem roi lon nhat.
type FunnelMetrics struct {
	LobbyCount        int     `json:"lobby_count"`
	AdmittedCount     int     `json:"admitted_count"`
	HoldCreatedCount  int     `json:"hold_created_count"`
	PaidOrdersCount   int     `json:"paid_orders_count"`
	TicketsIssued     int     `json:"tickets_issued"`
	AdmitRatePercent  float64 `json:"admit_rate_percent"`
	HoldRatePercent   float64 `json:"hold_rate_percent"`
	PayRatePercent    float64 `json:"pay_rate_percent"`
	BiggestDropStage  string  `json:"biggest_drop_stage"`
	BiggestDropRate   float64 `json:"biggest_drop_rate_percent"`
}

// TechnicalMetrics phan 3: Ky thuat (chi ghi nhan so lieu that khi he thong thu thap duoc).
type TechnicalMetrics struct {
	HasTelemetry      bool     `json:"has_telemetry"`
	PeakRPS           *float64 `json:"peak_rps,omitempty"`
	P99LatencyMs      *float64 `json:"p99_latency_ms,omitempty"`
	AvgAdmitRatePerS  *float64 `json:"avg_admit_rate_per_s,omitempty"`
	LoadSheddingCount int      `json:"load_shedding_count"`
	IncidentCount     int      `json:"incident_count"`
}

// RuleHitMetric tan suat kich hoat cua mot rule anti-bot.
type RuleHitMetric struct {
	Rule string `json:"rule"`
	Hits int    `json:"hits"`
}

// FraudMetrics phan 4: Gian lan (tong quyet dinh anti-bot, chan, lan cham, rule hang dau).
type FraudMetrics struct {
	TotalEvaluated  int             `json:"total_evaluated"`
	AllowedCount    int             `json:"allowed_count"`
	ChallengedCount int             `json:"challenged_count"`
	SlowLaneCount   int             `json:"slow_lane_count"`
	BlockedCount    int             `json:"blocked_count"`
	BlockedQueue    int             `json:"blocked_queue_sessions"`
	TopFiredRules   []RuleHitMetric `json:"top_fired_rules"`
}

// ExperienceMetrics phan 5: Trai nghiem phong cho & tro ly AI.
type ExperienceMetrics struct {
	HasChatTelemetry     bool     `json:"has_chat_telemetry"`
	TotalQuestions       int      `json:"total_questions"`
	AutoResolvedPercent  *float64 `json:"auto_resolved_percent,omitempty"`
	TokenUsed            int64    `json:"token_used"`
}

// PostSaleMetrics gom tron bo so lieu do SQL/he thong tinh cho 6 phan bao cao (EV-168).
type PostSaleMetrics struct {
	EventID     uuid.UUID         `json:"event_id"`
	Title       string            `json:"title"`
	Venue       string            `json:"venue"`
	Status      EventStatus       `json:"status"`
	SaleStartAt time.Time         `json:"sale_start_at"`
	SaleEndAt   *time.Time        `json:"sale_end_at,omitempty"`
	ComputedAt  time.Time         `json:"computed_at"`
	Commerce    CommerceMetrics   `json:"commerce"`
	Funnel      FunnelMetrics     `json:"funnel"`
	Technical   TechnicalMetrics  `json:"technical"`
	Fraud       FraudMetrics      `json:"fraud"`
	Experience  ExperienceMetrics `json:"experience"`
}

// SaleReport anh xa dong trong bang sale_reports.
type SaleReport struct {
	ID          uuid.UUID       `json:"id"`
	EventID     uuid.UUID       `json:"event_id"`
	Metrics     json.RawMessage `json:"metrics"`
	Narrative   string          `json:"narrative"`
	Model       string          `json:"model"`
	GeneratedAt time.Time       `json:"generated_at"`
}

// FinalizeDerived tinh toan cac chi so dan xuat (fill rate, AOV, conversion rate, diem roi pheu)
// mot cach xac dinh tu so lieu tho SQL de LLM chi viec dien giai (EV-168 AC-1).
func (m *PostSaleMetrics) FinalizeDerived(lastPaidAt *time.Time) {
	totalQuota := 0
	for i := range m.Commerce.Tiers {
		t := &m.Commerce.Tiers[i]
		if t.Currency == "" {
			t.Currency = "VND"
		}
		if t.Quota > 0 {
			rem := t.Quota - t.Sold
			if rem < 0 {
				rem = 0
			}
			t.Remaining = rem
			t.FillRatePercent = round2(float64(t.Sold) * 100.0 / float64(t.Quota))
			totalQuota += t.Quota
		}
	}
	m.Commerce.TotalTicketsQuota = totalQuota
	if m.Commerce.Currency == "" {
		m.Commerce.Currency = "VND"
		if len(m.Commerce.Tiers) > 0 && m.Commerce.Tiers[0].Currency != "" {
			m.Commerce.Currency = m.Commerce.Tiers[0].Currency
		}
	}
	if totalQuota > 0 {
		m.Commerce.OverallFillRatePercent = round2(float64(m.Commerce.TicketsSold) * 100.0 / float64(totalQuota))
	}
	if m.Commerce.PaidOrders > 0 {
		m.Commerce.AverageOrderValueCents = m.Commerce.GrossRevenueCents / int64(m.Commerce.PaidOrders)
	}
	if totalQuota > 0 && m.Commerce.TicketsSold >= totalQuota && lastPaidAt != nil && !m.SaleStartAt.IsZero() {
		sec := int64(lastPaidAt.Sub(m.SaleStartAt).Seconds())
		if sec < 0 {
			sec = 0
		}
		m.Commerce.SellOutSeconds = &sec
	}

	if m.Funnel.LobbyCount > 0 {
		m.Funnel.AdmitRatePercent = round2(float64(m.Funnel.AdmittedCount) * 100.0 / float64(m.Funnel.LobbyCount))
	}
	if m.Funnel.AdmittedCount > 0 {
		m.Funnel.HoldRatePercent = round2(float64(m.Funnel.HoldCreatedCount) * 100.0 / float64(m.Funnel.AdmittedCount))
	}
	if m.Funnel.HoldCreatedCount > 0 {
		m.Funnel.PayRatePercent = round2(float64(m.Funnel.PaidOrdersCount) * 100.0 / float64(m.Funnel.HoldCreatedCount))
	}

	type step struct {
		name string
		from int
		to   int
	}
	steps := []step{
		{name: "lobby_to_admitted", from: m.Funnel.LobbyCount, to: m.Funnel.AdmittedCount},
		{name: "admitted_to_hold", from: m.Funnel.AdmittedCount, to: m.Funnel.HoldCreatedCount},
		{name: "hold_to_paid", from: m.Funnel.HoldCreatedCount, to: m.Funnel.PaidOrdersCount},
	}
	bestStage := "none"
	bestDrop := 0.0
	for _, s := range steps {
		if s.from <= 0 {
			continue
		}
		dropped := float64(s.from-s.to) * 100.0 / float64(s.from)
		if dropped < 0 {
			dropped = 0
		}
		if dropped > bestDrop || bestStage == "none" {
			bestDrop = dropped
			bestStage = s.name
		}
	}
	m.Funnel.BiggestDropStage = bestStage
	m.Funnel.BiggestDropRate = round2(bestDrop)
}

func round2(v float64) float64 {
	return math.Round(v*100) / 100
}
