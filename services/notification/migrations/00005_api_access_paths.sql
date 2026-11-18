-- +goose Up
-- notification-api-plan §1 (NX-1, NX-2), retention/auto-read, message state
-- for out-of-order edits/deletes, and the click-through target columns.
SET LOCAL lock_timeout = '5s';

-- The old (recipient, state, created_at) index puts state in the middle, so the
-- "all" inbox needs a merge + Sort. Replaced by NX-1 and NX-2.
DROP INDEX notification.idx_notifications_recipient_state_created;

-- NX-1 inbox "all", keyset (created_at, id) DESC.
CREATE INDEX idx_notifications_inbox
    ON notification.notifications (recipient_user_id, created_at DESC, id DESC);

-- NX-2 unread: list, badge count (≤100), mark-read by channel. Rows leave the
-- index as they are read, so it stays small. INCLUDE lets badges skip the heap
-- once the visibility map is set (bitmap scans read it before VACUUM).
CREATE INDEX idx_notifications_unread
    ON notification.notifications (recipient_user_id, created_at DESC, id DESC)
    INCLUDE (community_id, channel_id, notification_type)
    WHERE read_at IS NULL AND state <> 'CANCELLED';

-- Auto-read sweep (D-N3): unread rows in id (UUIDv7 = time) order, so the
-- sweep reads only stale unread rows. Retention needs no index: it walks the
-- primary key, which is time ordered because ids are UUIDv7 made at insert.
-- (NX-3 for notification_deliveries waits for the delivery worker, N3.)
CREATE INDEX idx_notifications_unread_id
    ON notification.notifications (id)
    WHERE read_at IS NULL AND state <> 'CANCELLED';

-- Click-through target (#7): the message's channel seq and thread, so the
-- client can jump without another lookup. Nullable: SYSTEM rows have none.
ALTER TABLE notification.notifications
    ADD COLUMN object_seq bigint,
    ADD COLUMN thread_id uuid;

-- message.edited / message.deleted / kick: the notifications of one message.
-- The predicate matches the queries' literal, so SYSTEM rows stay out.
CREATE INDEX idx_notifications_object
    ON notification.notifications (object_id)
    WHERE object_type = 'message';

-- Last known state of a message, so events arriving out of order (SQS has no
-- ordering) cannot resurrect a deleted or older preview: an edit applies only
-- with a higher revision, a delete is final, and message.created arriving
-- after either uses this row. Kept 30 days (longer than SQS + DLQ retention).
CREATE TABLE notification.message_states (
    message_id  uuid PRIMARY KEY,
    revision    bigint NOT NULL,
    preview     text,
    deleted     boolean NOT NULL DEFAULT false,
    updated_at  timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT chk_message_states_preview_len CHECK (char_length(preview) <= 200)
);
-- Janitor sweep of old states.
CREATE INDEX idx_message_states_updated ON notification.message_states (updated_at);

-- Outbox (event-backbone §2.1, §2.4).
UPDATE notification.outbox_events SET next_attempt_at = created_at WHERE next_attempt_at IS NULL;
ALTER TABLE notification.outbox_events
    ALTER COLUMN next_attempt_at SET DEFAULT now(),
    ALTER COLUMN next_attempt_at SET NOT NULL;
CREATE INDEX idx_notification_outbox_created_brin ON notification.outbox_events USING brin (created_at);

-- +goose Down
DROP INDEX IF EXISTS notification.idx_notification_outbox_created_brin;
ALTER TABLE notification.outbox_events ALTER COLUMN next_attempt_at DROP NOT NULL, ALTER COLUMN next_attempt_at DROP DEFAULT;
DROP TABLE IF EXISTS notification.message_states;
DROP INDEX IF EXISTS notification.idx_notifications_object;
ALTER TABLE notification.notifications DROP COLUMN thread_id, DROP COLUMN object_seq;
DROP INDEX IF EXISTS notification.idx_notifications_unread_id;
DROP INDEX IF EXISTS notification.idx_notifications_unread;
DROP INDEX IF EXISTS notification.idx_notifications_inbox;
CREATE INDEX idx_notifications_recipient_state_created
    ON notification.notifications (recipient_user_id, state, created_at DESC);
