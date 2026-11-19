-- +goose Up
-- Account erasure saga (DELETION.md): a grace-period request can be
-- cancelled; the deletion worker claims due requests with a durable lease and
-- tracks one completion step per owning service before the profile becomes
-- DELETED.

ALTER TABLE identity.account_deletion_requests
    DROP CONSTRAINT chk_account_deletion_state,
    ADD CONSTRAINT chk_account_deletion_state CHECK (
        state IN ('REQUESTED', 'SCHEDULED', 'PROCESSING', 'PAUSED_LEGAL_HOLD', 'COMPLETED', 'FAILED', 'CANCELLED')
    ),
    ADD COLUMN lease_owner     text,
    ADD COLUMN lease_until     timestamptz,
    ADD COLUMN attempts        integer NOT NULL DEFAULT 0,
    ADD COLUMN started_at      timestamptz,
    ADD COLUMN last_emitted_at timestamptz,
    ADD COLUMN cancelled_at    timestamptz;

-- Worker claim: SCHEDULED rows due now, oldest first. The existing
-- idx_account_deletion_due (state, scheduled_for) already serves
-- `state = 'SCHEDULED' AND scheduled_for <= now() ORDER BY scheduled_for`.
-- Stale PROCESSING rows (re-emit / time out) are rare and served by the same index.

CREATE TABLE identity.account_deletion_steps (
    request_id   uuid NOT NULL REFERENCES identity.account_deletion_requests (id) ON DELETE CASCADE,
    service      text NOT NULL,
    status       text NOT NULL DEFAULT 'PENDING',
    completed_at timestamptz,
    updated_at   timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (request_id, service),
    CONSTRAINT chk_account_deletion_steps_service CHECK (
        service IN ('messaging', 'community', 'notification', 'subscription')
    ),
    CONSTRAINT chk_account_deletion_steps_status CHECK (status IN ('PENDING', 'DONE'))
);

-- +goose Down
DROP TABLE IF EXISTS identity.account_deletion_steps;
ALTER TABLE identity.account_deletion_requests
    DROP COLUMN IF EXISTS cancelled_at,
    DROP COLUMN IF EXISTS last_emitted_at,
    DROP COLUMN IF EXISTS started_at,
    DROP COLUMN IF EXISTS attempts,
    DROP COLUMN IF EXISTS lease_until,
    DROP COLUMN IF EXISTS lease_owner,
    DROP CONSTRAINT chk_account_deletion_state,
    ADD CONSTRAINT chk_account_deletion_state CHECK (
        state IN ('REQUESTED', 'SCHEDULED', 'PROCESSING', 'PAUSED_LEGAL_HOLD', 'COMPLETED', 'FAILED')
    );
