-- +goose Up
-- M3 (messaging-api-plan §3.7, §6 D-M5): internal content deletion (#28),
-- channel retention jobs, and purging attachment objects of tombstoned messages.
--
-- goose runs this file in one transaction, so every ACCESS EXCLUSIVE lock below
-- is held until COMMIT; lock_timeout makes the migration fail fast instead of
-- queueing behind (and then blocking) live traffic. CHECK constraints are added
-- NOT VALID here (no scan); 00011 validates them in its own transaction under
-- SHARE UPDATE EXCLUSIVE, which does not block reads or writes.
SET LOCAL lock_timeout = '5s';

-- #28: account deletion is its own reason so audits can tell it from USER/MODERATOR.
ALTER TABLE messaging.messages DROP CONSTRAINT chk_messages_delete_reason;
ALTER TABLE messaging.messages ADD CONSTRAINT chk_messages_delete_reason CHECK (
    delete_reason IS NULL OR delete_reason IN ('USER', 'MODERATOR', 'RETENTION', 'LEGAL', 'ACCOUNT_DELETION')
) NOT VALID;

-- Attachment purge: tombstoning a message moves its assets to PURGE_PENDING in
-- the same statement; cmd/asset-scanner deletes the object and sets PURGED.
-- The scanner lease query only reads UPLOADED/FINALIZED, so it never sees these.
ALTER TABLE messaging.uploaded_assets DROP CONSTRAINT chk_uploaded_assets_upload_state;
ALTER TABLE messaging.uploaded_assets ADD CONSTRAINT chk_uploaded_assets_upload_state CHECK (
    upload_state IN ('INITIATED', 'UPLOADED', 'FINALIZED', 'ABORTED', 'PURGE_PENDING', 'PURGED')
) NOT VALID;

-- Purge janitor: purge_after is "next attempt at" (set on tombstone, pushed
-- forward by the claim as a lease). Ordered walk of the small waiting set:
-- WHERE upload_state = 'PURGE_PENDING' AND purge_after <= now() ORDER BY purge_after
ALTER TABLE messaging.uploaded_assets ADD COLUMN purge_after timestamptz;
CREATE INDEX idx_uploaded_assets_purge_pending
    ON messaging.uploaded_assets (purge_after) WHERE upload_state = 'PURGE_PENDING';

-- Retention worker lease (no transaction held across batches). Neither column is
-- indexed, so lease renewals stay HOT updates.
ALTER TABLE messaging.message_retention_jobs
    ADD COLUMN lease_owner text,
    ADD COLUMN lease_until timestamptz,
    ADD COLUMN processed_count bigint NOT NULL DEFAULT 0,
    ADD CONSTRAINT chk_message_retention_jobs_processed CHECK (processed_count >= 0);

-- At most one open job per channel: a second enqueue for the same channel
-- updates the open job instead of racing it (ON CONFLICT on this index).
CREATE UNIQUE INDEX uq_message_retention_jobs_open_channel
    ON messaging.message_retention_jobs (channel_id)
    WHERE state IN ('PENDING', 'RUNNING');

-- Worker claim: oldest PENDING or lease-expired RUNNING job. The old index
-- (state IN ('PENDING','FAILED')) cannot serve that predicate, and FAILED is now
-- terminal (nothing reads it), so it only cost writes.
DROP INDEX messaging.idx_message_retention_jobs_state_created;
CREATE INDEX idx_message_retention_jobs_open_created
    ON messaging.message_retention_jobs (created_at)
    WHERE state IN ('PENDING', 'RUNNING');

-- Enqueue starts a new job after the last DONE job's cursor (every seq at or
-- below it is already DELETED), so a channel is never rescanned from seq 0.
CREATE INDEX idx_message_retention_jobs_done_channel
    ON messaging.message_retention_jobs (channel_id, cursor_seq DESC)
    WHERE state = 'DONE';

-- +goose Down
DROP INDEX IF EXISTS messaging.idx_message_retention_jobs_done_channel;
DROP INDEX IF EXISTS messaging.idx_message_retention_jobs_open_created;
CREATE INDEX idx_message_retention_jobs_state_created
    ON messaging.message_retention_jobs (state, created_at)
    WHERE state IN ('PENDING', 'FAILED');
DROP INDEX IF EXISTS messaging.uq_message_retention_jobs_open_channel;
ALTER TABLE messaging.message_retention_jobs
    DROP CONSTRAINT chk_message_retention_jobs_processed,
    DROP COLUMN processed_count,
    DROP COLUMN lease_until,
    DROP COLUMN lease_owner;
DROP INDEX IF EXISTS messaging.idx_uploaded_assets_purge_pending;
ALTER TABLE messaging.uploaded_assets DROP COLUMN purge_after;
ALTER TABLE messaging.uploaded_assets DROP CONSTRAINT chk_uploaded_assets_upload_state;
ALTER TABLE messaging.uploaded_assets ADD CONSTRAINT chk_uploaded_assets_upload_state CHECK (
    upload_state IN ('INITIATED', 'UPLOADED', 'FINALIZED', 'ABORTED')
);
ALTER TABLE messaging.messages DROP CONSTRAINT chk_messages_delete_reason;
ALTER TABLE messaging.messages ADD CONSTRAINT chk_messages_delete_reason CHECK (
    delete_reason IS NULL OR delete_reason IN ('USER', 'MODERATOR', 'RETENTION', 'LEGAL')
);
