-- +goose Up
CREATE TABLE identity.user_preferences (
    id                       uuid PRIMARY KEY,
    user_id                  uuid NOT NULL REFERENCES identity.user_profiles (id) ON DELETE RESTRICT,
    allow_dm                 boolean NOT NULL DEFAULT false,
    allow_mentions           boolean NOT NULL DEFAULT true,
    allow_discovery          boolean NOT NULL DEFAULT false,
    allow_behavior_tracking  boolean NOT NULL DEFAULT false,
    allow_ai_features        boolean NOT NULL DEFAULT false,
    allow_model_training     boolean NOT NULL DEFAULT false,
    safety_filter_level      smallint NOT NULL DEFAULT 1,
    notify_push              boolean NOT NULL DEFAULT true,
    notify_email             boolean NOT NULL DEFAULT false,
    digest_frequency         text NOT NULL DEFAULT 'OFF',
    privacy_policy_version   text,
    consent_updated_at       timestamptz,
    created_at               timestamptz NOT NULL DEFAULT now(),
    updated_at               timestamptz NOT NULL DEFAULT now(),
    version                  bigint NOT NULL DEFAULT 1,
    CONSTRAINT uq_user_preferences_user UNIQUE (user_id),
    CONSTRAINT chk_user_preferences_digest CHECK (
        digest_frequency IN ('OFF', 'INSTANT', 'DAILY', 'WEEKLY')
    ),
    CONSTRAINT chk_user_preferences_safety CHECK (
        safety_filter_level BETWEEN 0 AND 3
    )
);

CREATE TABLE identity.user_topic_interests (
    id          uuid PRIMARY KEY,
    user_id     uuid NOT NULL REFERENCES identity.user_profiles (id) ON DELETE RESTRICT,
    topic_key   varchar(100) NOT NULL,
    weight      numeric(5, 4) NOT NULL,
    source      text NOT NULL,
    captured_at timestamptz NOT NULL,
    expires_at  timestamptz,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),
    version     bigint NOT NULL DEFAULT 1,
    CONSTRAINT uq_user_topic_interests UNIQUE (user_id, topic_key, source),
    CONSTRAINT chk_user_topic_interests_source CHECK (source IN ('EXPLICIT', 'IMPORTED')),
    CONSTRAINT chk_user_topic_interests_weight CHECK (weight >= 0 AND weight <= 1)
);

CREATE INDEX idx_user_topic_interests_user_weight
    ON identity.user_topic_interests (user_id, weight DESC);

CREATE TABLE identity.user_blocks (
    id              uuid PRIMARY KEY,
    blocker_user_id uuid NOT NULL REFERENCES identity.user_profiles (id) ON DELETE RESTRICT,
    blocked_user_id uuid NOT NULL,
    reason_code     text,
    expires_at      timestamptz,
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now(),
    version         bigint NOT NULL DEFAULT 1,
    CONSTRAINT uq_user_blocks UNIQUE (blocker_user_id, blocked_user_id),
    CONSTRAINT chk_user_blocks_self CHECK (blocker_user_id <> blocked_user_id),
    CONSTRAINT chk_user_blocks_reason CHECK (
        reason_code IS NULL OR reason_code IN ('USER_CHOICE', 'SAFETY')
    )
);

-- +goose Down
DROP TABLE IF EXISTS identity.user_blocks;
DROP TABLE IF EXISTS identity.user_topic_interests;
DROP TABLE IF EXISTS identity.user_preferences;
