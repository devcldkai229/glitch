-- +goose Up
-- notification-api-plan §1 (NX-1…NX-4) and the click-through target columns.
SET LOCAL lock_timeout = '5s';

-- The old (recipient, state, created_at) index puts state in the middle, so the
-- "all" inbox needs a merge + Sort. Replaced by NX-1 and NX-2.
DROP INDEX notification.idx_notifications_recipient_state_created;

-- NX-1 inbox "all", keyset (created_at, id) DESC.
CREATE INDEX idx_notifications_inbox
    ON notification.notifications (recipient_user_id, created_at DESC, id DESC);

-- NX-2 unread: list, badge count (≤100), mark-read by channel. INCLUDE makes
-- the per-community/channel badge an index-only scan; rows leave the index as
-- they are read, so it stays small.
CREATE INDEX idx_notifications_unread
    ON notification.notifications (recipient_user_id, created_at DESC, id DESC)
    INCLUDE (community_id, channel_id, notification_type)
    WHERE read_at IS NULL AND state <> 'CANCELLED';

-- NX-3 delivery worker claim: only rows still to send.
DROP INDEX notification.idx_notification_deliveries_state_next_attempt;
CREATE INDEX idx_notification_deliveries_due
    ON notification.notification_deliveries (next_attempt_at)
    WHERE state IN ('PENDING', 'RETRYING');

-- NX-4 retention sweep: append-only table, created_at follows insert order.
CREATE INDEX idx_notifications_created_brin
    ON notification.notifications USING brin (created_at);

-- Click-through target (#7): the message's channel seq and thread, so the
-- client can jump without another lookup. Nullable: SYSTEM rows have none.
ALTER TABLE notification.notifications
    ADD COLUMN object_seq bigint,
    ADD COLUMN thread_id uuid;

-- message.edited / message.deleted / moderation: the notifications of one
-- message (refresh or drop the stored preview). Partial: SYSTEM rows have none.
CREATE INDEX idx_notifications_object
    ON notification.notifications (object_id)
    WHERE object_id IS NOT NULL;

-- Outbox (event-backbone §2.1, §2.4).
UPDATE notification.outbox_events SET next_attempt_at = created_at WHERE next_attempt_at IS NULL;
ALTER TABLE notification.outbox_events
    ALTER COLUMN next_attempt_at SET DEFAULT now(),
    ALTER COLUMN next_attempt_at SET NOT NULL;
CREATE INDEX idx_notification_outbox_created_brin ON notification.outbox_events USING brin (created_at);

-- +goose Down
DROP INDEX IF EXISTS notification.idx_notification_outbox_created_brin;
DROP INDEX IF EXISTS notification.idx_notifications_object;
ALTER TABLE notification.outbox_events ALTER COLUMN next_attempt_at DROP NOT NULL, ALTER COLUMN next_attempt_at DROP DEFAULT;
ALTER TABLE notification.notifications DROP COLUMN thread_id, DROP COLUMN object_seq;
DROP INDEX IF EXISTS notification.idx_notifications_created_brin;
DROP INDEX IF EXISTS notification.idx_notification_deliveries_due;
CREATE INDEX idx_notification_deliveries_state_next_attempt
    ON notification.notification_deliveries (state, next_attempt_at);
DROP INDEX IF EXISTS notification.idx_notifications_unread;
DROP INDEX IF EXISTS notification.idx_notifications_inbox;
CREATE INDEX idx_notifications_recipient_state_created
    ON notification.notifications (recipient_user_id, state, created_at DESC);
