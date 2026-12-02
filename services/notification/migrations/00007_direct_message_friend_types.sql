-- +goose Up
-- New notification types for direct messages and friend requests (GL-ADR-031).
-- A DM notification has community_id NULL and channel_id = the conversation id
-- (both columns are already nullable). The new CHECK is a superset of the old
-- one, so it is added NOT VALID and validated in 00008.
SET LOCAL lock_timeout = '5s';
ALTER TABLE notification.notifications DROP CONSTRAINT chk_notifications_type;
ALTER TABLE notification.notifications ADD CONSTRAINT chk_notifications_type CHECK (
    notification_type IN ('MENTION', 'REPLY', 'INVITE', 'SYSTEM', 'DIRECT_MESSAGE', 'FRIEND_REQUEST', 'FRIEND_ACCEPTED')
) NOT VALID;

-- +goose Down
ALTER TABLE notification.notifications DROP CONSTRAINT chk_notifications_type;
ALTER TABLE notification.notifications ADD CONSTRAINT chk_notifications_type CHECK (
    notification_type IN ('MENTION', 'REPLY', 'INVITE', 'SYSTEM')
) NOT VALID;
