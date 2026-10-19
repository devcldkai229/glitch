-- +goose Up
CREATE TABLE notification.notifications (
    id                 uuid PRIMARY KEY,
    recipient_user_id  uuid NOT NULL,
    community_id       uuid,
    channel_id         uuid,
    source_event_id    uuid NOT NULL,
    notification_type  text NOT NULL,
    actor_user_id      uuid,
    object_type        text,
    object_id          uuid,
    title              text,
    body_preview       text,
    priority           smallint NOT NULL DEFAULT 0,
    state              text NOT NULL DEFAULT 'PENDING',
    delivered_at       timestamptz,
    read_at            timestamptz,
    expires_at         timestamptz,
    created_at         timestamptz NOT NULL DEFAULT now(),
    updated_at         timestamptz NOT NULL DEFAULT now(),
    version            bigint NOT NULL DEFAULT 1,
    CONSTRAINT uq_notifications_idempotency UNIQUE (
        recipient_user_id, source_event_id, notification_type
    ),
    CONSTRAINT chk_notifications_type CHECK (
        notification_type IN ('MENTION', 'REPLY', 'INVITE', 'SYSTEM')
    ),
    CONSTRAINT chk_notifications_state CHECK (
        state IN ('PENDING', 'DELIVERED', 'READ', 'CANCELLED')
    )
);

CREATE INDEX idx_notifications_recipient_state_created
    ON notification.notifications (recipient_user_id, state, created_at DESC);

CREATE TABLE notification.notification_deliveries (
    id              uuid PRIMARY KEY,
    notification_id uuid NOT NULL REFERENCES notification.notifications (id) ON DELETE CASCADE,
    transport       text NOT NULL,
    provider_ref    text,
    state           text NOT NULL DEFAULT 'PENDING',
    attempt_count   integer NOT NULL DEFAULT 0,
    next_attempt_at timestamptz,
    last_error_code text,
    sent_at         timestamptz,
    delivered_at    timestamptz,
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now(),
    version         bigint NOT NULL DEFAULT 1,
    CONSTRAINT uq_notification_deliveries_transport UNIQUE (notification_id, transport),
    CONSTRAINT chk_notification_deliveries_transport CHECK (
        transport IN ('IN_APP', 'WEB_PUSH', 'EMAIL')
    ),
    CONSTRAINT chk_notification_deliveries_state CHECK (
        state IN ('PENDING', 'RETRYING', 'DELIVERED', 'FAILED')
    )
);

CREATE INDEX idx_notification_deliveries_state_next_attempt
    ON notification.notification_deliveries (state, next_attempt_at);

-- +goose Down
DROP TABLE IF EXISTS notification.notification_deliveries;
DROP TABLE IF EXISTS notification.notifications;
