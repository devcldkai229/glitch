-- +goose Up
-- A host (or moderator) can remove a viewer from the broadcast: no new
-- playback grant, live-lane ticket or WebRTC seat, and HLS reads refused.
ALTER TABLE broadcast.broadcast_moderation_actions DROP CONSTRAINT chk_broadcast_moderation_actions_action;
ALTER TABLE broadcast.broadcast_moderation_actions ADD CONSTRAINT chk_broadcast_moderation_actions_action
    CHECK (action IN ('BAN_CHAT', 'UNBAN_CHAT', 'TIMEOUT_CHAT', 'BAN_WATCH', 'UNBAN_WATCH',
        'DELETE_MESSAGE', 'SLOW_MODE', 'DISABLE_GIFTS', 'ENABLE_GIFTS', 'FORCE_END'));
-- Serves WatchBans (broadcast_id = $1 AND action IN (...) ORDER BY created_at): the
-- latest ban/unban per viewer of one broadcast, read by watch admission and origin auth.
CREATE INDEX idx_broadcast_moderation_watch ON broadcast.broadcast_moderation_actions (broadcast_id, created_at, id)
    WHERE action IN ('BAN_WATCH', 'UNBAN_WATCH');

-- +goose Down
DROP INDEX IF EXISTS broadcast.idx_broadcast_moderation_watch;
ALTER TABLE broadcast.broadcast_moderation_actions DROP CONSTRAINT chk_broadcast_moderation_actions_action;
ALTER TABLE broadcast.broadcast_moderation_actions ADD CONSTRAINT chk_broadcast_moderation_actions_action CHECK (action IN ('BAN_CHAT', 'UNBAN_CHAT', 'TIMEOUT_CHAT',
    'DELETE_MESSAGE', 'SLOW_MODE', 'DISABLE_GIFTS', 'ENABLE_GIFTS', 'FORCE_END'));
