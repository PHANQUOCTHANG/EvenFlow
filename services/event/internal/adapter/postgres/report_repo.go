package postgres

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/eventflow/eventflow/services/event/internal/domain"
	"github.com/google/uuid"
)

// ErrReportNotFound khi su kien chua co ban bao cao nao trong sale_reports.
var ErrReportNotFound = errors.New("sale report not found")

// ReportRepository tinh so lieu bao cao sau ban bang SQL va luu vao sale_reports (EV-168).
type ReportRepository struct{ db *sql.DB }

// NewReportRepository tao ReportRepository.
func NewReportRepository(db *sql.DB) *ReportRepository {
	return &ReportRepository{db: db}
}

// ComputePostSaleMetrics chay cac truy van SQL tong hop so lieu cho 6 phan bao cao.
func (r *ReportRepository) ComputePostSaleMetrics(ctx context.Context, eventID uuid.UUID) (*domain.PostSaleMetrics, error) {
	var m domain.PostSaleMetrics
	var venue sql.NullString
	var status string
	var saleEndAt sql.NullTime

	err := r.db.QueryRowContext(ctx, `
		SELECT id, title, venue, status, sale_start_at, sale_end_at
		  FROM events
		 WHERE id = $1`,
		eventID,
	).Scan(&m.EventID, &m.Title, &venue, &status, &m.SaleStartAt, &saleEndAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domain.ErrEventNotFound
		}
		return nil, err
	}
	m.Venue = venue.String
	m.Status = domain.EventStatus(status)
	if saleEndAt.Valid {
		t := saleEndAt.Time.UTC()
		m.SaleEndAt = &t
	}
	m.ComputedAt = time.Now().UTC()

	// 1. Thuong mai theo tung hang ve (chi tinh don da PAID/ISSUED va ve khong VOID/REFUNDED).
	tierRows, err := r.db.QueryContext(ctx, `
		SELECT tt.id,
		       tt.name,
		       tt.price_cents,
		       tt.currency,
		       tt.quota,
		       COALESCE(SUM(CASE WHEN o.status IN ('PAID', 'ISSUED') THEN oi.quantity ELSE 0 END), 0) AS sold_qty,
		       COALESCE(SUM(CASE WHEN o.status IN ('PAID', 'ISSUED') THEN oi.quantity * oi.unit_cents ELSE 0 END), 0) AS revenue_cents
		  FROM ticket_types tt
		  LEFT JOIN order_items oi ON oi.ticket_type_id = tt.id
		  LEFT JOIN orders o ON o.id = oi.order_id AND o.event_id = tt.event_id
		 WHERE tt.event_id = $1
		 GROUP BY tt.id, tt.name, tt.price_cents, tt.currency, tt.quota
		 ORDER BY tt.price_cents DESC, tt.name ASC`,
		eventID,
	)
	if err != nil {
		return nil, err
	}
	defer tierRows.Close()

	tiers := make([]domain.TierReportMetric, 0)
	for tierRows.Next() {
		var t domain.TierReportMetric
		if err := tierRows.Scan(
			&t.TicketTypeID,
			&t.Name,
			&t.PriceCents,
			&t.Currency,
			&t.Quota,
			&t.Sold,
			&t.RevenueCents,
		); err != nil {
			return nil, err
		}
		m.Commerce.TicketsSold += t.Sold
		tiers = append(tiers, t)
	}
	if err := tierRows.Err(); err != nil {
		return nil, err
	}
	m.Commerce.Tiers = tiers

	var lastPaid sql.NullTime
	if err := r.db.QueryRowContext(ctx, `
		SELECT COALESCE(COUNT(*), 0),
		       COALESCE(SUM(total_cents), 0),
		       MAX(updated_at)
		  FROM orders
		 WHERE event_id = $1 AND status IN ('PAID', 'ISSUED')`,
		eventID,
	).Scan(&m.Commerce.PaidOrders, &m.Commerce.GrossRevenueCents, &lastPaid); err != nil {
		return nil, err
	}

	// 2. Pheu chuyen doi: lobby -> admitted -> hold -> paid -> issued.
	if err := r.db.QueryRowContext(ctx, `
		SELECT COALESCE(COUNT(*), 0),
		       COALESCE(COUNT(*) FILTER (WHERE state IN ('ADMITTED', 'COMPLETED') OR admitted_at IS NOT NULL), 0),
		       COALESCE(COUNT(*) FILTER (WHERE state = 'BLOCKED'), 0)
		  FROM queue_sessions
		 WHERE event_id = $1`,
		eventID,
	).Scan(&m.Funnel.LobbyCount, &m.Funnel.AdmittedCount, &m.Fraud.BlockedQueue); err != nil {
		return nil, err
	}

	if err := r.db.QueryRowContext(ctx, `
		SELECT COALESCE(COUNT(*), 0),
		       COALESCE(COUNT(*) FILTER (WHERE status IN ('PAID', 'ISSUED')), 0)
		  FROM orders
		 WHERE event_id = $1`,
		eventID,
	).Scan(&m.Funnel.HoldCreatedCount, &m.Funnel.PaidOrdersCount); err != nil {
		return nil, err
	}

	if err := r.db.QueryRowContext(ctx, `
		SELECT COALESCE(COUNT(*), 0)
		  FROM tickets t
		  JOIN orders o ON o.id = t.order_id
		 WHERE o.event_id = $1 AND t.status IN ('ISSUED', 'CHECKED_IN')`,
		eventID,
	).Scan(&m.Funnel.TicketsIssued); err != nil {
		return nil, err
	}

	// 4. Gian lan (bot_decisions).
	if err := r.db.QueryRowContext(ctx, `
		SELECT COALESCE(COUNT(*), 0),
		       COALESCE(COUNT(*) FILTER (WHERE action = 'ALLOW'), 0),
		       COALESCE(COUNT(*) FILTER (WHERE action = 'CHALLENGE'), 0),
		       COALESCE(COUNT(*) FILTER (WHERE action = 'SLOW_LANE'), 0),
		       COALESCE(COUNT(*) FILTER (WHERE action = 'BLOCK'), 0)
		  FROM bot_decisions
		 WHERE event_id = $1`,
		eventID,
	).Scan(
		&m.Fraud.TotalEvaluated,
		&m.Fraud.AllowedCount,
		&m.Fraud.ChallengedCount,
		&m.Fraud.SlowLaneCount,
		&m.Fraud.BlockedCount,
	); err != nil {
		return nil, err
	}

	ruleRows, err := r.db.QueryContext(ctx, `
		SELECT r AS rule, COUNT(*) AS hits
		  FROM bot_decisions bd, unnest(bd.fired_rules) AS r
		 WHERE bd.event_id = $1
		 GROUP BY r
		 ORDER BY hits DESC, r ASC
		 LIMIT 10`,
		eventID,
	)
	if err != nil {
		return nil, err
	}
	defer ruleRows.Close()

	rules := make([]domain.RuleHitMetric, 0)
	for ruleRows.Next() {
		var rh domain.RuleHitMetric
		if err := ruleRows.Scan(&rh.Rule, &rh.Hits); err != nil {
			return nil, err
		}
		rules = append(rules, rh)
	}
	if err := ruleRows.Err(); err != nil {
		return nil, err
	}
	m.Fraud.TopFiredRules = rules

	var lastPaidPtr *time.Time
	if lastPaid.Valid {
		t := lastPaid.Time.UTC()
		lastPaidPtr = &t
	}
	m.FinalizeDerived(lastPaidPtr)
	return &m, nil
}

// SaveReport luu ban bao cao sau ban vao bang sale_reports.
func (r *ReportRepository) SaveReport(ctx context.Context, rep *domain.SaleReport) error {
	if rep.ID == uuid.Nil {
		rep.ID = uuid.New()
	}
	if rep.GeneratedAt.IsZero() {
		rep.GeneratedAt = time.Now().UTC()
	}
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO sale_reports (id, event_id, metrics, narrative, model, generated_at)
		VALUES ($1, $2, $3, $4, $5, $6)`,
		rep.ID,
		rep.EventID,
		[]byte(rep.Metrics),
		rep.Narrative,
		rep.Model,
		rep.GeneratedAt,
	)
	return err
}

// GetLatestReportByEventID tra ve bao cao moi nhat cua mot su kien.
func (r *ReportRepository) GetLatestReportByEventID(ctx context.Context, eventID uuid.UUID) (*domain.SaleReport, error) {
	var rep domain.SaleReport
	var rawMetrics []byte
	var narrative, model sql.NullString

	err := r.db.QueryRowContext(ctx, `
		SELECT id, event_id, metrics, narrative, model, generated_at
		  FROM sale_reports
		 WHERE event_id = $1
		 ORDER BY generated_at DESC
		 LIMIT 1`,
		eventID,
	).Scan(&rep.ID, &rep.EventID, &rawMetrics, &narrative, &model, &rep.GeneratedAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrReportNotFound
		}
		return nil, err
	}
	rep.Metrics = rawMetrics
	rep.Narrative = narrative.String
	rep.Model = model.String
	return &rep, nil
}
