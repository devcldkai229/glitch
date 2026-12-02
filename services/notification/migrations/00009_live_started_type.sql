-- +goose Up
-- A friend went live (GL-ADR-040): Notification tells the host's accepted
-- friends when a PUBLIC broadcast starts. Superset of the previous CHECK, so it
-- is added NOT VALID and validated in 00010.
SET LOCAL lock_timeout = '5s';
ALTER TABLE notification.notifications DROP CONSTRAINT chk_notifications_type;
ALTER TABLE notification.notifications ADD CONSTRAINT chk_notifications_type CHECK (
    notification_type IN ('MENTION', 'REPLY', 'INVITE', 'SYSTEM', 'DIRECT_MESSAGE', 'FRIEND_REQUEST', 'FRIEND_ACCEPTED', 'LIVE_STARTED')
) NOT VALID;

-- +goose Down
ALTER TABLE notification.notifications DROP CONSTRAINT chk_notifications_type;
ALTER TABLE notification.notifications ADD CONSTRAINT chk_notifications_type CHECK (
    notification_type IN ('MENTION', 'REPLY', 'INVITE', 'SYSTEM', 'DIRECT_MESSAGE', 'FRIEND_REQUEST', 'FRIEND_ACCEPTED')
) NOT VALID;
