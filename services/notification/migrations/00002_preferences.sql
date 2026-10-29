-- +goose Up
CREATE TABLE notification.notification_preferences (
    id              uuid PRIMARY KEY,
    user_id         uuid NOT NULL,
    community_id    uuid,
    channel_id      uuid,
    scope_type      text NOT NULL,
    mute_until      timestamptz,
    mentions_only   boolean NOT NULL DEFAULT false,
    deliver_in_app  boolean NOT NULL DEFAULT true,
    deliver_email   boolean NOT NULL DEFAULT false,
    quiet_hours     jsonb,
    digest_mode     text NOT NULL DEFAULT 'OFF',
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now(),
    version         bigint NOT NULL DEFAULT 1,
    CONSTRAINT uq_notification_preferences_scope UNIQUE NULLS NOT DISTINCT (
        user_id, scope_type, community_id, channel_id
    ),
    CONSTRAINT chk_notification_preferences_scope_type CHECK (
        scope_type IN ('GLOBAL', 'COMMUNITY', 'CHANNEL')
    ),
    CONSTRAINT chk_notification_preferences_digest_mode CHECK (
        digest_mode IN ('OFF', 'INSTANT', 'DAILY', 'WEEKLY')
    ),
    CONSTRAINT chk_notification_preferences_scope CHECK (
        (scope_type = 'GLOBAL' AND community_id IS NULL AND channel_id IS NULL)
        OR (scope_type = 'COMMUNITY' AND community_id IS NOT NULL AND channel_id IS NULL)
        OR (scope_type = 'CHANNEL' AND community_id IS NOT NULL AND channel_id IS NOT NULL)
    )
);

-- +goose Down
DROP TABLE IF EXISTS notification.notification_preferences;
