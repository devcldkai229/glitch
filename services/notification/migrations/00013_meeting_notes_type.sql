-- +goose Up
-- Meeting notes (AI-11 Voice Memory, GL-ADR-064): a participant's meeting
-- notes are ready, or an action item assigned to them was confirmed.
-- Superset of the previous CHECK, so it is added NOT VALID and validated in 00014.
SET LOCAL lock_timeout = '5s';
ALTER TABLE notification.notifications DROP CONSTRAINT chk_notifications_type;
ALTER TABLE notification.notifications ADD CONSTRAINT chk_notifications_type CHECK (
    notification_type IN ('MENTION', 'REPLY', 'INVITE', 'SYSTEM', 'DIRECT_MESSAGE', 'FRIEND_REQUEST', 'FRIEND_ACCEPTED', 'LIVE_STARTED', 'PAYMENT', 'MEETING_NOTES')
) NOT VALID;

-- +goose Down
ALTER TABLE notification.notifications DROP CONSTRAINT chk_notifications_type;
ALTER TABLE notification.notifications ADD CONSTRAINT chk_notifications_type CHECK (
    notification_type IN ('MENTION', 'REPLY', 'INVITE', 'SYSTEM', 'DIRECT_MESSAGE', 'FRIEND_REQUEST', 'FRIEND_ACCEPTED', 'LIVE_STARTED', 'PAYMENT')
) NOT VALID;
