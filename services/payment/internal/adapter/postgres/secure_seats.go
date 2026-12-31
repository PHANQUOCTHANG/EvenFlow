package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// secureSeats chot ve cho don vua thu duoc tien (EV-151, BR-O1). Phai chay trong transaction dang khoa don.
//
//   - Hold con mo: danh dau consumed ngay tai day, khong doi toi luc phat ve. Neu doi, hold het han trong
//     khe giua PAID va ISSUED se bi sweeper tra kho va ve bi ban lan hai.
//   - Hold da bi sweeper tra kho (webhook toi sau han giu cho): ve co the da thuoc ve nguoi khac, nen phai
//     tru kho lai. Khong du ve thi tra false va KHONG thay doi gi; ben goi chuyen don sang REFUNDING.
//
// Khoa dong seat_holds (FOR UPDATE) xep hang voi UPDATE ... WHERE released_at IS NULL cua sweeper: ben toi sau
// luon thay ket qua cua ben toi truoc. Redis co the phong len tam thoi sau khi tru kho lai; job doi soat ton
// kho (EV-132) dua ve khop, con Postgres van la chot chan.
func secureSeats(ctx context.Context, tx pgx.Tx, orderID string) (bool, error) {
	// SAVEPOINT: don nhieu hold ma chi giu lai duoc mot phan thi hoan tac tat ca.
	sp, err := tx.Begin(ctx)
	if err != nil {
		return false, fmt.Errorf("tao savepoint chot ve that bai: %w", err)
	}
	defer func() { _ = sp.Rollback(ctx) }() // no-op neu da commit

	type hold struct {
		id, ticketTypeID string
		bucket, quantity int
		released         bool
	}
	rows, err := sp.Query(ctx, `
		SELECT id::text, ticket_type_id::text, bucket, quantity, released_at IS NOT NULL
		FROM seat_holds
		WHERE order_id = $1::uuid AND consumed_at IS NULL
		ORDER BY ticket_type_id, id
		FOR UPDATE;
	`, orderID)
	if err != nil {
		return false, fmt.Errorf("khoa seat_holds that bai: %w", err)
	}
	holds, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (hold, error) {
		var h hold
		err := row.Scan(&h.id, &h.ticketTypeID, &h.bucket, &h.quantity, &h.released)
		return h, err
	})
	if err != nil {
		return false, fmt.Errorf("doc seat_holds that bai: %w", err)
	}

	for _, h := range holds {
		bucket := h.bucket
		if h.released {
			// Uu tien bucket cu; het thi lay bucket bat ky con du. Dong khoa xong duoc kiem lai dieu kien
			// available, nen hai webhook dong thoi khong the cung lay mot ve.
			err := sp.QueryRow(ctx, `
				SELECT bucket FROM ticket_inventory
				WHERE ticket_type_id = $1::uuid AND available >= $2
				ORDER BY (bucket = $3) DESC, bucket
				LIMIT 1
				FOR UPDATE;
			`, h.ticketTypeID, h.quantity, h.bucket).Scan(&bucket)
			if errors.Is(err, pgx.ErrNoRows) {
				return false, nil
			}
			if err != nil {
				return false, fmt.Errorf("tim kho de giu lai ve that bai: %w", err)
			}
			if _, err := sp.Exec(ctx, `
				UPDATE ticket_inventory SET available = available - $3
				WHERE ticket_type_id = $1::uuid AND bucket = $2;
			`, h.ticketTypeID, bucket, h.quantity); err != nil {
				return false, fmt.Errorf("tru kho giu lai ve that bai: %w", err)
			}
		}
		if _, err := sp.Exec(ctx, `
			UPDATE seat_holds SET released_at = NULL, consumed_at = now(), bucket = $2
			WHERE id = $1::uuid;
		`, h.id, bucket); err != nil {
			return false, fmt.Errorf("danh dau hold da dung that bai: %w", err)
		}
	}
	if err := sp.Commit(ctx); err != nil {
		return false, fmt.Errorf("chot ve that bai: %w", err)
	}
	return true, nil
}
