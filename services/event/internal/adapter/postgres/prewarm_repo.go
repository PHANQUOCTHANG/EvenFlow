package postgres

import (
	"context"
	"database/sql"
	"time"

	"github.com/eventflow/eventflow/services/event/internal/domain"
)

// PrewarmRepository doc danh sach su kien can theo doi de tinh cua so pre-warm (EV-192).
type PrewarmRepository struct{ db *sql.DB }

// NewPrewarmRepository tao repository doc lich pre-warm.
func NewPrewarmRepository(db *sql.DB) *PrewarmRepository {
	return &PrewarmRepository{db: db}
}

// ListPrewarmCandidates tra cac su kien SCHEDULED hoac ON_SALE/SOLD_OUT co sale_start_at >= earliestSaleStart.
func (r *PrewarmRepository) ListPrewarmCandidates(
	ctx context.Context,
	earliestSaleStart time.Time,
) ([]domain.PrewarmEventCandidate, error) {
	if r == nil || r.db == nil {
		return nil, nil
	}
	rows, err := r.db.QueryContext(ctx, `
		SELECT e.id, e.title, e.status, e.sale_start_at, COALESCE(SUM(tt.quota), 0) AS total_quota
		  FROM events e
		  LEFT JOIN ticket_types tt ON tt.event_id = e.id
		 WHERE (
		         e.status = 'SCHEDULED'
		         OR (e.status IN ('ON_SALE', 'SOLD_OUT') AND e.sale_start_at >= $1)
		       )
		 GROUP BY e.id, e.title, e.status, e.sale_start_at
		 ORDER BY e.sale_start_at ASC, e.id ASC`,
		earliestSaleStart.UTC(),
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []domain.PrewarmEventCandidate
	for rows.Next() {
		var c domain.PrewarmEventCandidate
		var status string
		if err := rows.Scan(&c.ID, &c.Title, &status, &c.SaleStartAt, &c.TotalQuota); err != nil {
			return nil, err
		}
		c.Status = domain.EventStatus(status)
		out = append(out, c)
	}
	return out, rows.Err()
}
