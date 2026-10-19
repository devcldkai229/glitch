-- +goose Up
CREATE TABLE notification.outbox_events (
    event_id          uuid PRIMARY KEY,
    aggregate_type    text NOT NULL,
    aggregate_id      uuid NOT NULL,
    aggregate_version bigint,
    event_type        text NOT NULL,
    schema_version    integer NOT NULL DEFAULT 1,
    occurred_at       timestamptz NOT NULL,
    created_at        timestamptz NOT NULL DEFAULT now(),
    payload           jsonb,
    headers           jsonb,
    traceparent       text,
    causal_event_id   uuid,
    published_at      timestamptz,
    attempts          integer NOT NULL DEFAULT 0,
    next_attempt_at   timestamptz,
    lease_owner       text,
    lease_until       timestamptz,
    failure_code      text
);

CREATE INDEX idx_notification_outbox_due
    ON notification.outbox_events (next_attempt_at, created_at)
    WHERE published_at IS NULL;

CREATE TABLE notification.consumer_inbox (
    consumer_name     text NOT NULL,
    source_event_id   uuid NOT NULL,
    first_received_at timestamptz NOT NULL DEFAULT now(),
    processed_at      timestamptz,
    result_hash       bytea,
    attempts          integer NOT NULL DEFAULT 0,
    state             text NOT NULL DEFAULT 'RECEIVED',
    next_attempt_at   timestamptz,
    lease_until       timestamptz,
    PRIMARY KEY (consumer_name, source_event_id)
);

-- +goose Down
DROP TABLE IF EXISTS notification.consumer_inbox;
DROP TABLE IF EXISTS notification.outbox_events;
