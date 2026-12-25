package postgresadapter

import (
	"context"
	"net/netip"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/eventflow/eventflow/services/antibot/internal/domain"
)

// DecisionRepo luu va doc bang bot_decisions trong Postgres (BR-B1).
type DecisionRepo struct {
	pool *pgxpool.Pool
}

func NewDecisionRepo(pool *pgxpool.Pool) *DecisionRepo {
	return &DecisionRepo{pool: pool}
}

func (r *DecisionRepo) Save(ctx context.Context, d domain.Decision) error {
	var ipVal any
	if d.IP != "" {
		if addr, err := netip.ParseAddr(d.IP); err == nil {
			ipVal = addr.String()
		}
	}
	rules := d.FiredRules
	if rules == nil {
		rules = []string{}
	}
	_, err := r.pool.Exec(ctx, `
		INSERT INTO bot_decisions (event_id, identity_id, device_fp, ip, score, action, fired_rules, created_at)
		VALUES (NULLIF($1, '')::uuid, NULLIF($2, '')::uuid, NULLIF($3, ''), NULLIF($4, '')::inet, $5, $6, $7, $8)`,
		d.EventID, d.IdentityID, d.DeviceFP, ipVal, d.Score, string(d.Action), rules, d.CreatedAt)
	return err
}

func (r *DecisionRepo) ListByEvent(ctx context.Context, eventID string, limit int) ([]domain.Decision, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, COALESCE(event_id::text, ''), COALESCE(identity_id::text, ''),
		       COALESCE(device_fp, ''), COALESCE(host(ip), ''), score::float8, action, fired_rules, created_at
		  FROM bot_decisions
		 WHERE ($1 = '' OR event_id = $1::uuid)
		 ORDER BY created_at DESC
		 LIMIT $2`, eventID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []domain.Decision
	for rows.Next() {
		var d domain.Decision
		var action string
		if err := rows.Scan(&d.ID, &d.EventID, &d.IdentityID, &d.DeviceFP, &d.IP, &d.Score, &action, &d.FiredRules, &d.CreatedAt); err != nil {
			return nil, err
		}
		d.Action = domain.Action(action)
		out = append(out, d)
	}
	return out, rows.Err()
}
