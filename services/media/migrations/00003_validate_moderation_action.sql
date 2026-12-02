-- +goose Up
-- Validate the wider moderation action CHECK from 00002 (SHARE UPDATE
-- EXCLUSIVE only; reads and writes continue).
ALTER TABLE media.media_moderation_actions VALIDATE CONSTRAINT chk_media_moderation_actions_action_v2;

-- +goose Down
SELECT 1;
