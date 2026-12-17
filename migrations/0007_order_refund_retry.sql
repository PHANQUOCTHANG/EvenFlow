-- +goose NO TRANSACTION
-- +goose Up
-- EV-154: theo doi lan hoan tien theo don.
--   refund_gateway_txn_id: cong da hoan xong (ma giao dich hoan). Ghi ngay sau khi cong tra thanh cong, truoc
--     transaction cap nhat REFUNDED; neu transaction do loi, lan sau chi ghi DB, khong goi cong lan hai.
--   refund_attempts / refund_retry_after: so lan cong tu choi va moc thu lai (gian dan). Sweeper hoan tien chi
--     thu lai khi da qua moc va chua vuot so lan toi da; consumer va endpoint Ops khong bi gioi han.
ALTER TABLE orders ADD COLUMN IF NOT EXISTS refund_gateway_txn_id TEXT;
ALTER TABLE orders ADD COLUMN IF NOT EXISTS refund_attempts INT NOT NULL DEFAULT 0;
ALTER TABLE orders ADD COLUMN IF NOT EXISTS refund_retry_after TIMESTAMPTZ;

-- Don can hoan theo su kien: GetPaidOrdersByEvent va sweeper (2 phut/vong/replica) khong quet ca bang orders.
CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_orders_event_refundable
    ON orders (event_id) WHERE status IN ('PAID', 'ISSUED', 'REFUNDING');

-- +goose Down
DROP INDEX CONCURRENTLY IF EXISTS idx_orders_event_refundable;
ALTER TABLE orders DROP COLUMN IF EXISTS refund_retry_after;
ALTER TABLE orders DROP COLUMN IF EXISTS refund_attempts;
ALTER TABLE orders DROP COLUMN IF EXISTS refund_gateway_txn_id;
