-- +goose Up
-- Account erasure (identity.user.deletion_started): one server-side job per
-- deletion request tombstones every message of the user in short, paced,
-- resumable batches instead of one long statement or a caller-driven loop.
--   RUNNING: keyset pass oldest → newest on idx_messages_author_created.
--   SWEEP:   second pass from started_at - 5 min for late commits.
--   DONE:    read cursors and leftover uploads purged, completion emitted.
CREATE TABLE messaging.user_content_purge_jobs (
    id                uuid PRIMARY KEY,
    user_id           uuid NOT NULL,
    request_id        uuid NOT NULL,
    state             text NOT NULL DEFAULT 'PENDING',
    cursor_created_at timestamptz,
    cursor_id         uuid,
    tombstoned        bigint NOT NULL DEFAULT 0,
    attempts          integer NOT NULL DEFAULT 0,
    lease_owner       text,
    lease_until       timestamptz,
    last_error_code   text,
    started_at        timestamptz,
    completed_at      timestamptz,
    created_at        timestamptz NOT NULL DEFAULT now(),
    updated_at        timestamptz NOT NULL DEFAULT now(),
    version           bigint NOT NULL DEFAULT 1,
    -- Redelivered / re-emitted deletion_started events map to the same job.
    CONSTRAINT uq_user_content_purge_jobs_request UNIQUE (request_id),
    CONSTRAINT chk_user_content_purge_jobs_state CHECK (
        state IN ('PENDING', 'RUNNING', 'SWEEP', 'DONE', 'FAILED')
    )
);

-- Claim: open jobs oldest first (PENDING, or RUNNING/SWEEP with an expired lease).
CREATE INDEX idx_user_content_purge_jobs_open
    ON messaging.user_content_purge_jobs (created_at)
    WHERE state IN ('PENDING', 'RUNNING', 'SWEEP');

-- +goose Down
DROP TABLE IF EXISTS messaging.user_content_purge_jobs;
