-- +goose Up
-- GLITCH Live (GL-ADR-040): a broadcast's host + cohost stage is a Media
-- session of context BROADCAST_STAGE (context_id = broadcast id). It reuses
-- the lease/fence admission unchanged; the stage holds at most 8 publishers.
-- Viewers never join the SFU room: they watch HLS through Broadcast Control.
SET LOCAL lock_timeout = '5s';

ALTER TABLE media.media_sessions DROP CONSTRAINT chk_media_sessions_context_type;
ALTER TABLE media.media_sessions ADD CONSTRAINT chk_media_sessions_context_type
    CHECK (context_type IN ('COMMUNITY_VOICE', 'BROADCAST_STAGE'));
ALTER TABLE media.media_sessions ADD CONSTRAINT chk_media_sessions_stage_limit
    CHECK (context_type <> 'BROADCAST_STAGE' OR user_limit BETWEEN 1 AND 8);

-- +goose Down
ALTER TABLE media.media_sessions DROP CONSTRAINT IF EXISTS chk_media_sessions_stage_limit;
ALTER TABLE media.media_sessions DROP CONSTRAINT chk_media_sessions_context_type;
ALTER TABLE media.media_sessions ADD CONSTRAINT chk_media_sessions_context_type
    CHECK (context_type IN ('COMMUNITY_VOICE'));
