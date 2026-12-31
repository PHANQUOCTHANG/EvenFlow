-- +goose Up
-- Danh sach cho khi su kien het ve han (BR-Q6, EVF-59 / EV-146).
-- Khong luu PII tho: chi tham chieu identities(id).
-- UNIQUE (event_id, identity_id) dam bao dang ky idempotent du retry hay double-click.
CREATE TABLE waitlist_entries (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    event_id    UUID NOT NULL REFERENCES events(id),
    identity_id UUID NOT NULL REFERENCES identities(id),
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (event_id, identity_id)
);

CREATE INDEX idx_waitlist_entries_event_created
    ON waitlist_entries (event_id, created_at ASC);

-- +goose Down
DROP TABLE IF EXISTS waitlist_entries;
