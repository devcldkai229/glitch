-- +goose Up
-- When the current conversation in a voice room started (Discord-style call
-- timer). Set when a session opens and again when someone joins a room that
-- had become empty (last_empty_at set); NULL on older rows means opened_at.
ALTER TABLE media.media_sessions ADD COLUMN active_since timestamptz;

-- +goose Down
ALTER TABLE media.media_sessions DROP COLUMN IF EXISTS active_since;
