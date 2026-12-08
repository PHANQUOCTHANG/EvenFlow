//go:build integration

package postgres_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
	_ "github.com/lib/pq"

	"github.com/eventflow/eventflow/libs/go/testx"
	"github.com/eventflow/eventflow/services/event/internal/adapter/postgres"
	"github.com/eventflow/eventflow/services/event/internal/domain"
)

func TestTichHop_ReportRepository_ComputeAndSave(t *testing.T) {
	ctx := context.Background()
	db, err := sql.Open("postgres", testx.Postgres(t))
	if err != nil {
		t.Fatalf("mo postgres: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	organizerID := uuid.New()
	buyerID := uuid.New()
	for _, id := range []uuid.UUID{organizerID, buyerID} {
		if _, err := db.Exec(`INSERT INTO identities (id, email, password_hash, role) VALUES ($1, $2, 'x', 'organizer')`,
			id, id.String()+"@report.local"); err != nil {
			t.Fatalf("insert identity: %v", err)
		}
	}

	t0 := time.Now().UTC().Add(-10 * time.Minute)
	evtRepo := postgres.NewEventRepository(db)
	evt, err := domain.NewEvent(organizerID, "rep-"+organizerID.String()[:8], "Report Concert", "Desc", "My Dinh",
		t0.Add(48*time.Hour), t0, nil)
	if err != nil {
		t.Fatalf("NewEvent: %v", err)
	}
	evt.Status = domain.StatusClosed
	if err := evtRepo.Create(ctx, evt); err != nil {
		t.Fatalf("Create event: %v", err)
	}

	tier, _ := domain.NewTicketTier(evt.ID, "VIP", 1_000_000, 10)
	if err := evtRepo.AddTier(ctx, tier); err != nil {
		t.Fatalf("AddTier: %v", err)
	}

	// Don PAID (2 ve) + don EXPIRED (1 ve) + queue_sessions + bot_decisions.
	orderPaid := uuid.New()
	orderExpired := uuid.New()
	if _, err := db.Exec(`
		INSERT INTO orders (id, event_id, identity_id, status, total_cents, currency, expires_at)
		VALUES ($1, $2, $3, 'PAID', 2000000, 'VND', now()),
		       ($4, $2, $3, 'EXPIRED', 1000000, 'VND', now())`,
		orderPaid, evt.ID, buyerID, orderExpired); err != nil {
		t.Fatalf("insert orders: %v", err)
	}
	if _, err := db.Exec(`
		INSERT INTO order_items (order_id, ticket_type_id, bucket, quantity, unit_cents)
		VALUES ($1, $2, 0, 2, 1000000)`, orderPaid, tier.ID); err != nil {
		t.Fatalf("insert order_items: %v", err)
	}
	for i := 0; i < 2; i++ {
		if _, err := db.Exec(`
			INSERT INTO tickets (order_id, ticket_type_id, jti, qr_sig, status)
			VALUES ($1, $2, $3, 'sig', 'ISSUED')`,
			orderPaid, tier.ID, uuid.New().String()); err != nil {
			t.Fatalf("insert ticket: %v", err)
		}
	}
	if _, err := db.Exec(`
		INSERT INTO queue_sessions (token, event_id, identity_id, rank, state, admitted_at)
		VALUES ($1, $2, $3, 1, 'ADMITTED', now()),
		       ($4, $2, $5, 2, 'BLOCKED', NULL)`,
		"tok-1-"+evt.ID.String()[:6], evt.ID, buyerID,
		"tok-2-"+evt.ID.String()[:6], organizerID); err != nil {
		t.Fatalf("insert queue_sessions: %v", err)
	}
	if _, err := db.Exec(`
		INSERT INTO bot_decisions (event_id, identity_id, score, action, fired_rules)
		VALUES ($1, $2, 0.920, 'BLOCK', ARRAY['R2_RATE_BURST', 'R5_HEADLESS']),
		       ($1, $2, 0.100, 'ALLOW', '{}')`, evt.ID, buyerID); err != nil {
		t.Fatalf("insert bot_decisions: %v", err)
	}

	repRepo := postgres.NewReportRepository(db)
	m, err := repRepo.ComputePostSaleMetrics(ctx, evt.ID)
	if err != nil {
		t.Fatalf("ComputePostSaleMetrics: %v", err)
	}
	if m.Commerce.GrossRevenueCents != 2_000_000 || m.Commerce.PaidOrders != 1 || m.Commerce.TicketsSold != 2 {
		t.Fatalf("unexpected commerce metrics: %+v", m.Commerce)
	}
	if m.Funnel.LobbyCount != 2 || m.Funnel.AdmittedCount != 1 || m.Funnel.TicketsIssued != 2 {
		t.Fatalf("unexpected funnel metrics: %+v", m.Funnel)
	}
	if m.Fraud.TotalEvaluated != 2 || m.Fraud.BlockedCount != 1 || len(m.Fraud.TopFiredRules) != 2 {
		t.Fatalf("unexpected fraud metrics: %+v", m.Fraud)
	}

	rawMetrics, _ := json.Marshal(m)
	saved := &domain.SaleReport{
		ID:        uuid.New(),
		EventID:   evt.ID,
		Metrics:   rawMetrics,
		Narrative: "# 1. Thuong mai\n...",
		Model:     "test-sql",
	}
	if err := repRepo.SaveReport(ctx, saved); err != nil {
		t.Fatalf("SaveReport: %v", err)
	}
	got, err := repRepo.GetLatestReportByEventID(ctx, evt.ID)
	if err != nil || got.Model != "test-sql" {
		t.Fatalf("GetLatestReportByEventID failed: err=%v got=%+v", err, got)
	}
}
