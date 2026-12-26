-- +goose Up
-- Event-driven discovery (scale review S1): an attachment source remembers the
-- message that carried it, so `message.deleted` stops serving its files at
-- once instead of at the next hourly recheck. Nullable: rows discovered before
-- this migration keep the hourly recheck. Metadata-only change (no rewrite).
ALTER TABLE lens.sources ADD COLUMN message_id uuid;

-- +goose Down
ALTER TABLE lens.sources DROP COLUMN IF EXISTS message_id;
