-- +goose Up
CREATE TABLE messaging.read_cursors (
    id                   uuid PRIMARY KEY,
    user_id              uuid NOT NULL,
    channel_id           uuid NOT NULL,
    last_read_seq        bigint NOT NULL DEFAULT 0,
    last_delivered_seq   bigint,
    read_at              timestamptz,
    device_sync_version  bigint NOT NULL DEFAULT 0,
    created_at           timestamptz NOT NULL DEFAULT now(),
    updated_at           timestamptz NOT NULL DEFAULT now(),
    version              bigint NOT NULL DEFAULT 1,
    CONSTRAINT uq_read_cursors_user_channel UNIQUE (user_id, channel_id)
);

CREATE INDEX idx_read_cursors_channel_last_read
    ON messaging.read_cursors (channel_id, last_read_seq);

CREATE TABLE messaging.message_retention_jobs (
    id              uuid PRIMARY KEY,
    community_id    uuid NOT NULL,
    channel_id      uuid NOT NULL,
    cursor_seq      bigint NOT NULL,
    cutoff_at       timestamptz NOT NULL,
    state           text NOT NULL DEFAULT 'PENDING',
    attempts        integer NOT NULL DEFAULT 0,
    last_error_code text,
    started_at      timestamptz,
    completed_at    timestamptz,
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now(),
    version         bigint NOT NULL DEFAULT 1,
    CONSTRAINT chk_message_retention_jobs_state CHECK (
        state IN ('PENDING', 'RUNNING', 'FAILED', 'DONE')
    )
);

CREATE INDEX idx_message_retention_jobs_state_created
    ON messaging.message_retention_jobs (state, created_at)
    WHERE state IN ('PENDING', 'FAILED');

-- +goose Down
DROP TABLE IF EXISTS messaging.message_retention_jobs;
DROP TABLE IF EXISTS messaging.read_cursors;
