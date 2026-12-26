-- +goose Up
-- Video in voice rooms (GL-ADR-032 Phase 2). A publish slot is the server's
-- grant to send one video source (CAMERA or SCREEN) in the room: the SFU only
-- accepts that source after a slot exists (LiveKit canPublishSources), and the
-- per-room caps (8 cameras, 2 screens by default) are counted here under the
-- session lock. A slot lives only while its admission is active: ending the
-- participant deletes its slots in the same transaction.
SET LOCAL lock_timeout = '5s';

CREATE TABLE media.media_publish_slots (
    participant_id  uuid NOT NULL REFERENCES media.media_participants (id) ON DELETE CASCADE,
    session_id      uuid NOT NULL REFERENCES media.media_sessions (id),
    source          text NOT NULL,
    created_at      timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT pk_media_publish_slots PRIMARY KEY (participant_id, source),
    CONSTRAINT chk_media_publish_slots_source CHECK (source IN ('CAMERA', 'SCREEN'))
);
-- Cap count per room and source: SELECT count(*) ... WHERE session_id = $1 AND source = $2.
CREATE INDEX idx_media_publish_slots_session ON media.media_publish_slots (session_id, source);

-- Moderators can stop someone's camera or screen share. The wider CHECK is
-- added NOT VALID (new writes only); 00003 validates it.
ALTER TABLE media.media_moderation_actions
    ADD CONSTRAINT chk_media_moderation_actions_action_v2 CHECK (
        action IN ('SERVER_MUTE', 'SERVER_UNMUTE', 'SERVER_DEAFEN', 'SERVER_UNDEAFEN', 'DISCONNECT',
                   'STOP_CAMERA', 'STOP_SCREEN')
    ) NOT VALID;
ALTER TABLE media.media_moderation_actions DROP CONSTRAINT chk_media_moderation_actions_action;

-- +goose Down
ALTER TABLE media.media_moderation_actions DROP CONSTRAINT IF EXISTS chk_media_moderation_actions_action_v2;
ALTER TABLE media.media_moderation_actions
    ADD CONSTRAINT chk_media_moderation_actions_action CHECK (
        action IN ('SERVER_MUTE', 'SERVER_UNMUTE', 'SERVER_DEAFEN', 'SERVER_UNDEAFEN', 'DISCONNECT')
    ) NOT VALID;
DROP TABLE IF EXISTS media.media_publish_slots;
