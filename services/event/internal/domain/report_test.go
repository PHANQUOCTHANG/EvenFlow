package domain_test

import (
	"testing"
	"time"

	"github.com/eventflow/eventflow/services/event/internal/domain"
	"github.com/google/uuid"
)

func TestPostSaleMetrics_FinalizeDerived(t *testing.T) {
	t0 := time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)
	lastPaid := t0.Add(420 * time.Second)

	t.Run("tinh du fill rate, AOV, sell_out_seconds va diem roi pheu", func(t *testing.T) {
		m := domain.PostSaleMetrics{
			EventID:     uuid.New(),
			Title:       "Rock Night",
			Status:      domain.StatusSoldOut,
			SaleStartAt: t0,
			Commerce: domain.CommerceMetrics{
				GrossRevenueCents: 300_000_000,
				PaidOrders:        100,
				TicketsSold:       200,
				Tiers: []domain.TierReportMetric{
					{TicketTypeID: uuid.New(), Name: "VIP", PriceCents: 2_000_000, Quota: 100, Sold: 100, RevenueCents: 200_000_000},
					{TicketTypeID: uuid.New(), Name: "GA", PriceCents: 1_000_000, Quota: 100, Sold: 100, RevenueCents: 100_000_000},
				},
			},
			Funnel: domain.FunnelMetrics{
				LobbyCount:       1000,
				AdmittedCount:    800, // drop 20%
				HoldCreatedCount: 200, // drop 75% (lon nhat)
				PaidOrdersCount:  100, // drop 50%
				TicketsIssued:    200,
			},
		}

		m.FinalizeDerived(&lastPaid)

		if m.Commerce.TotalTicketsQuota != 200 {
			t.Fatalf("TotalTicketsQuota=%d, want 200", m.Commerce.TotalTicketsQuota)
		}
		if m.Commerce.OverallFillRatePercent != 100 {
			t.Fatalf("OverallFillRatePercent=%.2f, want 100", m.Commerce.OverallFillRatePercent)
		}
		if m.Commerce.AverageOrderValueCents != 3_000_000 {
			t.Fatalf("AOV=%d, want 3000000", m.Commerce.AverageOrderValueCents)
		}
		if m.Commerce.SellOutSeconds == nil || *m.Commerce.SellOutSeconds != 420 {
			t.Fatalf("SellOutSeconds=%v, want 420", m.Commerce.SellOutSeconds)
		}
		if m.Funnel.BiggestDropStage != "admitted_to_hold" || m.Funnel.BiggestDropRate != 75 {
			t.Fatalf("BiggestDrop=%s (%.2f%%), want admitted_to_hold (75%%)", m.Funnel.BiggestDropStage, m.Funnel.BiggestDropRate)
		}
	})

	t.Run("su kien rong khong chia cho 0 va sell_out_seconds nil khi chua ban het", func(t *testing.T) {
		m := domain.PostSaleMetrics{
			EventID:     uuid.New(),
			SaleStartAt: t0,
			Commerce: domain.CommerceMetrics{
				Tiers: []domain.TierReportMetric{
					{Name: "VIP", Quota: 50, Sold: 10},
				},
			},
		}

		m.FinalizeDerived(nil)

		if m.Commerce.SellOutSeconds != nil {
			t.Fatalf("expected nil SellOutSeconds when not sold out, got %d", *m.Commerce.SellOutSeconds)
		}
		if m.Commerce.AverageOrderValueCents != 0 {
			t.Fatalf("expected 0 AOV with 0 orders, got %d", m.Commerce.AverageOrderValueCents)
		}
		if m.Funnel.BiggestDropStage != "none" || m.Funnel.BiggestDropRate != 0 {
			t.Fatalf("unexpected funnel drop on empty data: %s %.2f", m.Funnel.BiggestDropStage, m.Funnel.BiggestDropRate)
		}
	})
}
