-- +goose Up
CREATE TABLE subscription.usage_periods (
    id              uuid PRIMARY KEY,
    subscriber_type text NOT NULL,
    subscriber_id   uuid NOT NULL,
    feature_key     varchar(100) NOT NULL,
    period_start    timestamptz NOT NULL,
    period_end      timestamptz NOT NULL,
    consumed        bigint NOT NULL DEFAULT 0,
    reserved        bigint NOT NULL DEFAULT 0,
    hard_limit      bigint,
    counter_version bigint NOT NULL DEFAULT 0,
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now(),
    version         bigint NOT NULL DEFAULT 1,
    CONSTRAINT chk_usage_periods_subscriber_type CHECK (
        subscriber_type IN ('USER', 'COMMUNITY')
    ),
    CONSTRAINT uq_usage_periods_subscriber_feature_start UNIQUE (
        subscriber_type, subscriber_id, feature_key, period_start
    ),
    CONSTRAINT chk_usage_periods_consumed CHECK (consumed >= 0),
    CONSTRAINT chk_usage_periods_reserved CHECK (reserved >= 0),
    CONSTRAINT chk_usage_periods_capacity CHECK (
        hard_limit IS NULL OR consumed + reserved <= hard_limit
    )
);

CREATE TABLE subscription.usage_reservations (
    id              uuid PRIMARY KEY,
    usage_period_id uuid NOT NULL REFERENCES subscription.usage_periods (id),
    operation_key   uuid NOT NULL,
    units           bigint NOT NULL,
    state           text NOT NULL,
    leased_until    timestamptz,
    committed_at    timestamptz,
    released_at     timestamptz,
    feature_context jsonb,
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now(),
    version         bigint NOT NULL DEFAULT 1,
    CONSTRAINT uq_usage_reservations_operation_key UNIQUE (operation_key),
    CONSTRAINT chk_usage_reservations_units CHECK (units > 0),
    CONSTRAINT chk_usage_reservations_state CHECK (
        state IN ('RESERVED', 'COMMITTED', 'RELEASED', 'EXPIRED')
    )
);

CREATE INDEX idx_usage_reservations_state_leased_until
    ON subscription.usage_reservations (state, leased_until)
    WHERE state = 'RESERVED';

CREATE TABLE subscription.usage_events (
    id              uuid PRIMARY KEY,
    event_key       uuid NOT NULL,
    subscriber_type text NOT NULL,
    subscriber_id   uuid NOT NULL,
    feature_key     varchar(100) NOT NULL,
    units           bigint NOT NULL,
    occurred_at     timestamptz NOT NULL,
    ingested_at     timestamptz NOT NULL DEFAULT now(),
    source_event_id uuid,
    origin_service  text,
    period_start    timestamptz NOT NULL,
    created_at      timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT uq_usage_events_event_key UNIQUE (event_key),
    CONSTRAINT chk_usage_events_subscriber_type CHECK (
        subscriber_type IN ('USER', 'COMMUNITY')
    )
);

CREATE INDEX idx_usage_events_subscriber_feature_occurred
    ON subscription.usage_events (subscriber_id, feature_key, occurred_at DESC);

-- +goose Down
DROP TABLE IF EXISTS subscription.usage_events;
DROP TABLE IF EXISTS subscription.usage_reservations;
DROP TABLE IF EXISTS subscription.usage_periods;
