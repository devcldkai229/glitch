-- +goose Up
-- ChatBanned / WatchBans read the latest ban or unban of a viewer in one
-- broadcast. idx_broadcast_moderation_bans could never serve ChatBanned (its
-- predicate lacks UNBAN_CHAT): on a busy broadcast (12k actions) the query
-- scanned them all, 27 ms. WatchBans sorted every watch action, 13.6 ms.
-- Measured with tools/load/perfdb.py + tools/load/explain-live.sql (synthetic
-- 200k broadcasts / 600k actions); see docs/perf/glint-live-baseline.md.
-- Both are read index-only, already in the order the queries want (no sort).
CREATE INDEX idx_broadcast_moderation_chat_latest ON broadcast.broadcast_moderation_actions
    (broadcast_id, target_user_id, created_at DESC, id DESC) INCLUDE (action, expires_at)
    WHERE action IN ('BAN_CHAT', 'UNBAN_CHAT', 'TIMEOUT_CHAT');
CREATE INDEX idx_broadcast_moderation_watch_latest ON broadcast.broadcast_moderation_actions
    (broadcast_id, target_user_id, created_at DESC, id DESC) INCLUDE (action)
    WHERE action IN ('BAN_WATCH', 'UNBAN_WATCH');
DROP INDEX IF EXISTS broadcast.idx_broadcast_moderation_bans;
DROP INDEX IF EXISTS broadcast.idx_broadcast_moderation_watch;

-- +goose Down
CREATE INDEX IF NOT EXISTS idx_broadcast_moderation_bans ON broadcast.broadcast_moderation_actions (broadcast_id, target_user_id)
    WHERE action IN ('BAN_CHAT', 'TIMEOUT_CHAT');
CREATE INDEX IF NOT EXISTS idx_broadcast_moderation_watch ON broadcast.broadcast_moderation_actions (broadcast_id, created_at, id)
    WHERE action IN ('BAN_WATCH', 'UNBAN_WATCH');
DROP INDEX IF EXISTS broadcast.idx_broadcast_moderation_chat_latest;
DROP INDEX IF EXISTS broadcast.idx_broadcast_moderation_watch_latest;
