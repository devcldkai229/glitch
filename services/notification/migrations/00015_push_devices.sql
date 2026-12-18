-- +goose Up
-- Mobile push (GL-ADR-069, contracts/notification-push.md): the user's Expo
-- push tokens, the MOBILE_PUSH transport on the existing delivery table (the
-- queue the delivery worker was planned for, N3), and the Expo tickets whose
-- receipts are checked later. Push text is generic: no message content is
-- ever stored here or sent to Expo.
SET LOCAL lock_timeout = '5s';

-- One row per Expo push token. A token belongs to the user signed in on that
-- phone: registering it again under another user moves it (UPDATE, so the
-- UNIQUE stays) unless its owner used it within the last day. A token the user
-- removes, Expo reports gone, or the per-user cap (10) pushes out is deleted,
-- so the table holds at most 10 rows per user.
CREATE TABLE notification.push_devices (
    id              uuid PRIMARY KEY,
    user_id         uuid NOT NULL,
    platform        text NOT NULL,
    expo_token      text NOT NULL,
    device_label    text NOT NULL DEFAULT '',
    locale          text NOT NULL DEFAULT 'en',
    last_seen_at    timestamptz NOT NULL,
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now(),
    version         bigint NOT NULL DEFAULT 1,
    CONSTRAINT uq_push_devices_expo_token UNIQUE (expo_token),
    CONSTRAINT chk_push_devices_platform CHECK (platform IN ('android', 'ios')),
    CONSTRAINT chk_push_devices_expo_token CHECK (char_length(expo_token) BETWEEN 20 AND 200),
    CONSTRAINT chk_push_devices_device_label CHECK (char_length(device_label) <= 80),
    CONSTRAINT chk_push_devices_locale CHECK (locale IN ('vi', 'en'))
);

-- Serves: the inbox insert's EXISTS (a device of the recipient), the
-- dispatcher's lookup (user_id = ANY($1)), GET /v1/push-devices (ORDER BY
-- last_seen_at DESC), the per-user cap and the account erasure delete.
CREATE INDEX idx_push_devices_user
    ON notification.push_devices (user_id, last_seen_at DESC);

-- MOBILE_PUSH joins the planned transports. NOT VALID here, validated in
-- 00016 (same two-step pattern as the notification types).
ALTER TABLE notification.notification_deliveries DROP CONSTRAINT chk_notification_deliveries_transport;
ALTER TABLE notification.notification_deliveries ADD CONSTRAINT chk_notification_deliveries_transport CHECK (
    transport IN ('IN_APP', 'WEB_PUSH', 'EMAIL', 'MOBILE_PUSH')
) NOT VALID;

-- Expo answers a send with one ticket per message; its receipt (about 15
-- minutes later) says whether the token is gone. Rows are deleted once
-- checked; they cascade with the device.
CREATE TABLE notification.push_tickets (
    ticket_id   text PRIMARY KEY,
    device_id   uuid NOT NULL,
    check_after timestamptz NOT NULL,
    created_at  timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT fk_push_tickets_device FOREIGN KEY (device_id)
        REFERENCES notification.push_devices (id) ON DELETE CASCADE,
    CONSTRAINT chk_push_tickets_ticket_id CHECK (char_length(ticket_id) BETWEEN 1 AND 100)
);

-- Serves: the receipt poll (check_after <= now ORDER BY check_after LIMIT n).
CREATE INDEX idx_push_tickets_check_after ON notification.push_tickets (check_after);

-- Serves: ON DELETE CASCADE from push_devices (FK lookups by device_id).
CREATE INDEX idx_push_tickets_device ON notification.push_tickets (device_id);

-- +goose Down
DROP TABLE IF EXISTS notification.push_tickets;
-- The old CHECK must hold again for later updates of the remaining rows.
DELETE FROM notification.notification_deliveries WHERE transport = 'MOBILE_PUSH';
ALTER TABLE notification.notification_deliveries DROP CONSTRAINT chk_notification_deliveries_transport;
ALTER TABLE notification.notification_deliveries ADD CONSTRAINT chk_notification_deliveries_transport CHECK (
    transport IN ('IN_APP', 'WEB_PUSH', 'EMAIL')
) NOT VALID;
DROP TABLE IF EXISTS notification.push_devices;
