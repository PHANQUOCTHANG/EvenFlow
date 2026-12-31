package idem

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// SQLStore luu khoa trong bang idempotency_keys qua database/sql (vd lib/pq cho service noi thang Postgres).
// Dung chung cau SQL, lease/ownership (created_at) va dinh dang response voi PostgresStore.
type SQLStore struct{ db *sql.DB }

// NewSQLStore tao store tren *sql.DB.
func NewSQLStore(db *sql.DB) *SQLStore { return &SQLStore{db: db} }

func (s *SQLStore) Begin(ctx context.Context, req Request, ttl, lease time.Duration) (Outcome, error) {
	identityID := identityParam(req.Identity)

	for range maxBeginAttempts {
		var token string
		err := s.db.QueryRowContext(ctx, beginSQL,
			req.Key, req.Endpoint, identityID, req.Hash, ttl.Seconds(), lease.Seconds()).Scan(&token)
		if err == nil {
			return Outcome{State: Acquired, Token: token}, nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return Outcome{}, fmt.Errorf("giu khoa: %w", err)
		}

		var (
			hash   string
			status sql.NullInt64
			raw    []byte
		)
		err = s.db.QueryRowContext(ctx, peekSQL, req.Key, req.Endpoint).Scan(&hash, &status, &raw)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return Outcome{}, fmt.Errorf("doc khoa: %w", err)
		}

		switch {
		case hash != req.Hash:
			return Outcome{State: Mismatch}, nil
		case !status.Valid:
			return Outcome{State: InProgress}, nil
		}
		res, err := decodeStored(int(status.Int64), raw)
		if err != nil {
			return Outcome{}, err
		}
		return Outcome{State: Replay, Response: res}, nil
	}
	return Outcome{}, errors.New("khong giu duoc khoa sau nhieu lan thu")
}

func (s *SQLStore) Complete(ctx context.Context, req Request, token string, res Response) error {
	raw, err := encodeStored(res)
	if err != nil {
		return err
	}
	// Truyen string(raw) de lib/pq va cac driver database/sql khong ma hoa []byte thanh bytea cho cot JSONB.
	result, err := s.db.ExecContext(ctx, completeSQL, req.Key, req.Endpoint, res.Status, string(raw), token)
	if err != nil {
		return fmt.Errorf("luu response: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("doc so dong da cap nhat: %w", err)
	}
	if affected == 0 {
		return ErrLeaseLost
	}
	return nil
}

func (s *SQLStore) Abandon(ctx context.Context, req Request, token string) error {
	if _, err := s.db.ExecContext(ctx, abandonSQL, req.Key, req.Endpoint, token); err != nil {
		return fmt.Errorf("xoa khoa: %w", err)
	}
	return nil
}
