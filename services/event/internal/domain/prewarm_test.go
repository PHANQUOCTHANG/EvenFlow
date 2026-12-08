package domain_test

import (
	"testing"
	"time"

	"github.com/eventflow/eventflow/services/event/internal/domain"
	"github.com/google/uuid"
)

func TestBuildPrewarmPlan(t *testing.T) {
	now := time.Date(2026, 12, 8, 13, 0, 0, 0, time.UTC)
	lead := 30 * time.Minute
	hold := 15 * time.Minute

	idSoon := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	idLater := uuid.MustParse("22222222-2222-2222-2222-222222222222")
	idExpired := uuid.MustParse("33333333-3333-3333-3333-333333333333")
	idDraft := uuid.MustParse("44444444-4444-4444-4444-444444444444")

	t.Run("trong cua so T0 - 30m kich hoat scale dinh", func(t *testing.T) {
		candidates := []domain.PrewarmEventCandidate{
			{ID: idSoon, Title: "Concert A", Status: domain.StatusScheduled, SaleStartAt: now.Add(29 * time.Minute), TotalQuota: 5000},
			{ID: idLater, Title: "Concert B", Status: domain.StatusScheduled, SaleStartAt: now.Add(2 * time.Hour), TotalQuota: 1000},
			{ID: idExpired, Title: "Old", Status: domain.StatusOnSale, SaleStartAt: now.Add(-20 * time.Minute), TotalQuota: 500},
			{ID: idDraft, Title: "Draft", Status: domain.StatusDraft, SaleStartAt: now.Add(5 * time.Minute), TotalQuota: 500},
		}

		plan := domain.BuildPrewarmPlan(now, lead, hold, candidates, nil)
		if !plan.PrewarmActive {
			t.Fatal("expected PrewarmActive=true inside [T0-30m, T0+15m]")
		}
		if len(plan.ActiveEvents) != 1 || plan.ActiveEvents[0].ID != idSoon {
			t.Fatalf("unexpected ActiveEvents: %+v", plan.ActiveEvents)
		}
		if len(plan.UpcomingEvents) != 1 || plan.UpcomingEvents[0].ID != idLater {
			t.Fatalf("unexpected UpcomingEvents: %+v", plan.UpcomingEvents)
		}
		if plan.NextWindowAt == nil || !plan.NextWindowAt.Equal(now.Add(90*time.Minute)) {
			t.Fatalf("unexpected NextWindowAt: %v", plan.NextWindowAt)
		}
		if got := plan.Targets["eventflow-gateway"].DesiredMinReplicas; got != 10 {
			t.Fatalf("gateway DesiredMinReplicas=%d, want 10", got)
		}
		if got := plan.Targets["eventflow-ai-worker"].DesiredMinReplicas; got != 6 {
			t.Fatalf("ai-worker DesiredMinReplicas=%d, want 6", got)
		}
	})

	t.Run("dung moc T0 - 30m cung da active", func(t *testing.T) {
		candidates := []domain.PrewarmEventCandidate{
			{ID: idSoon, Title: "Exact boundary", Status: domain.StatusScheduled, SaleStartAt: now.Add(30 * time.Minute)},
		}
		plan := domain.BuildPrewarmPlan(now, lead, hold, candidates, nil)
		if !plan.PrewarmActive {
			t.Fatal("expected PrewarmActive=true exactly at T0-30m")
		}
	})

	t.Run("dang ON_SALE trong cua so hold van giu dinh", func(t *testing.T) {
		candidates := []domain.PrewarmEventCandidate{
			{ID: idSoon, Title: "OnSale Hold", Status: domain.StatusOnSale, SaleStartAt: now.Add(-10 * time.Minute)},
		}
		plan := domain.BuildPrewarmPlan(now, lead, hold, candidates, nil)
		if !plan.PrewarmActive {
			t.Fatal("expected PrewarmActive=true while inside post-T0 hold")
		}
	})

	t.Run("doi lich lui ra xa -> ha ve baseline de HPA tu thu nho", func(t *testing.T) {
		candidates := []domain.PrewarmEventCandidate{
			{ID: idSoon, Title: "Rescheduled", Status: domain.StatusScheduled, SaleStartAt: now.Add(45 * time.Minute)},
		}
		plan := domain.BuildPrewarmPlan(now, lead, hold, candidates, nil)
		if plan.PrewarmActive {
			t.Fatal("expected PrewarmActive=false when sale_start_at moved past T0+30m")
		}
		if len(plan.UpcomingEvents) != 1 {
			t.Fatalf("expected 1 upcoming event, got %d", len(plan.UpcomingEvents))
		}
		if got := plan.Targets["eventflow-gateway"].DesiredMinReplicas; got != 2 {
			t.Fatalf("gateway DesiredMinReplicas=%d, want 2 (baseline)", got)
		}
	})

	t.Run("clamp target va sort deterministic", func(t *testing.T) {
		custom := map[string]domain.PrewarmTargetReplicas{
			"eventflow-custom": {BaseMin: 0, PeakMin: 1},
		}
		idA := uuid.MustParse("aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa")
		idB := uuid.MustParse("bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb")
		candidates := []domain.PrewarmEventCandidate{
			{ID: idB, Title: "B", Status: domain.StatusScheduled, SaleStartAt: now.Add(10 * time.Minute)},
			{ID: idA, Title: "A", Status: domain.StatusScheduled, SaleStartAt: now.Add(10 * time.Minute)},
		}
		plan := domain.BuildPrewarmPlan(now, 0, -1, candidates, custom)
		if plan.LeadSeconds != int64(domain.DefaultPrewarmLead.Seconds()) {
			t.Fatalf("LeadSeconds=%d, want %d", plan.LeadSeconds, int64(domain.DefaultPrewarmLead.Seconds()))
		}
		if plan.HoldSeconds != int64(domain.DefaultPrewarmHold.Seconds()) {
			t.Fatalf("HoldSeconds=%d, want %d", plan.HoldSeconds, int64(domain.DefaultPrewarmHold.Seconds()))
		}
		if plan.ActiveEvents[0].ID != idA {
			t.Fatalf("expected deterministic ID order, got %s first", plan.ActiveEvents[0].ID)
		}
		if got := plan.Targets["eventflow-custom"].DesiredMinReplicas; got != 1 {
			t.Fatalf("expected clamped DesiredMinReplicas=1, got %d", got)
		}
	})
}
