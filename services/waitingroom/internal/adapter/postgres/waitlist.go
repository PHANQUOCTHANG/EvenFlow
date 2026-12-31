package postgresadapter

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/eventflow/eventflow/services/waitingroom/internal/app"
	"github.com/eventflow/eventflow/services/waitingroom/internal/domain"
)

// WaitlistRepo luu dang ky waitlist vao bang waitlist_entries (migrations/0007_waitlist.sql).
// Hien thuc app.WaitlistRepo.
type WaitlistRepo struct {
	pool *pgxpool.Pool
}

func NewWaitlistRepo(pool *pgxpool.Pool) *WaitlistRepo { return &WaitlistRepo{pool: pool} }

// JoinWaitlist ghi danh mot cach idempotent dua tren UNIQUE (event_id, identity_id).
// Lan dau chen thanh cong -> AlreadyJoined = false.
// Neu da ton tai (retry / double-click / race) -> doc lai created_at goc, AlreadyJoined = true.
func (r *WaitlistRepo) JoinWaitlist(ctx context.Context, eventID, identityID string) (domain.WaitlistEntry, error) {
	var joinedAt time.Time
	err := r.pool.QueryRow(ctx,
		`INSERT INTO waitlist_entries (event_id, identity_id)
		 VALUES ($1, $2)
		 ON CONFLICT (event_id, identity_id) DO NOTHING
		 RETURNING created_at`,
		eventID, identityID).Scan(&joinedAt)
	if err == nil {
		return domain.WaitlistEntry{
			EventID:       eventID,
			IdentityID:    identityID,
			JoinedAt:      joinedAt.UTC(),
			AlreadyJoined: false,
		}, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return domain.WaitlistEntry{}, fmt.Errorf("ghi waitlist_entries: %w", err)
	}
	err = r.pool.QueryRow(ctx,
		`SELECT created_at
		 FROM waitlist_entries
		 WHERE event_id = $1 AND identity_id = $2`,
		eventID, identityID).Scan(&joinedAt)
	if err != nil {
		return domain.WaitlistEntry{}, fmt.Errorf("doc waitlist_entries da ton tai: %w", err)
	}
	return domain.WaitlistEntry{
		EventID:       eventID,
		IdentityID:    identityID,
		JoinedAt:      joinedAt.UTC(),
		AlreadyJoined: true,
	}, nil
}

// NewAuditAndWaitlistFromEnv mo MOT pool Postgres dung chung cho ca Ops audit va waitlist.
// Thieu/sai DATABASE_URL -> ca hai interface deu nil thuan (fail-closed 503 khi goi).
func NewAuditAndWaitlistFromEnv(ctx context.Context, getenv func(string) string, log *slog.Logger) (app.Auditor, app.WaitlistRepo, func()) {
	pool, closeFn := openPoolFromEnv(ctx, getenv, log)
	if pool == nil {
		return nil, nil, closeFn
	}
	return NewAuditor(pool), NewWaitlistRepo(pool), closeFn
}
