-- +goose Up
-- Payment notifications (GL-ADR-058): the Payment Service's events tell the
-- payer that a payment succeeded, failed, or was refunded. Superset of the
-- previous CHECK, so it is added NOT VALID and validated in 00012.
SET LOCAL lock_timeout = '5s';
ALTER TABLE notification.notifications DROP CONSTRAINT chk_notifications_type;
ALTER TABLE notification.notifications ADD CONSTRAINT chk_notifications_type CHECK (
    notification_type IN ('MENTION', 'REPLY', 'INVITE', 'SYSTEM', 'DIRECT_MESSAGE', 'FRIEND_REQUEST', 'FRIEND_ACCEPTED', 'LIVE_STARTED', 'PAYMENT')
) NOT VALID;

-- +goose Down
ALTER TABLE notification.notifications DROP CONSTRAINT chk_notifications_type;
ALTER TABLE notification.notifications ADD CONSTRAINT chk_notifications_type CHECK (
    notification_type IN ('MENTION', 'REPLY', 'INVITE', 'SYSTEM', 'DIRECT_MESSAGE', 'FRIEND_REQUEST', 'FRIEND_ACCEPTED', 'LIVE_STARTED')
) NOT VALID;
