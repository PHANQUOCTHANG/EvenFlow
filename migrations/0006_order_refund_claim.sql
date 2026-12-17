-- +goose Up
-- EV-154: quyen hoan tien theo don co thoi han (lease). Consumer event.cancelled, sweeper hoan tien va
-- endpoint Ops co the cung chay tren mot su kien; chi tien trinh dat duoc lease moi goi cong thanh toan,
-- de mot don khong bi hoan hai lan. NULL hoac da qua han = khong ai giu.
ALTER TABLE orders ADD COLUMN refund_claimed_until TIMESTAMPTZ;

-- +goose Down
ALTER TABLE orders DROP COLUMN IF EXISTS refund_claimed_until;
