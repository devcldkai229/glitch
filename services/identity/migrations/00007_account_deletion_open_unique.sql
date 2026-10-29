-- +goose Up
-- At most one open deletion request per user (completed/failed do not block a later request).
CREATE UNIQUE INDEX uq_account_deletion_open_user
    ON identity.account_deletion_requests (user_id)
    WHERE state IN ('REQUESTED', 'SCHEDULED', 'PROCESSING', 'PAUSED_LEGAL_HOLD');

-- +goose Down
DROP INDEX IF EXISTS identity.uq_account_deletion_open_user;
