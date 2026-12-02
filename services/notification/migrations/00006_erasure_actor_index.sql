-- +goose Up
-- Account erasure: scrub the previews of message notifications whose actor
-- is the erased user (other people's inboxes). Query:
--   SELECT id FROM notification.notifications
--    WHERE actor_user_id = $1 AND object_type = 'message' AND body_preview IS NOT NULL
--    LIMIT 1000
-- The partial predicate matches the query literal; SYSTEM rows stay out.
CREATE INDEX idx_notifications_actor_message
    ON notification.notifications (actor_user_id)
    WHERE object_type = 'message' AND body_preview IS NOT NULL;

-- +goose Down
DROP INDEX IF EXISTS notification.idx_notifications_actor_message;
