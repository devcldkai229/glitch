-- +goose Up
-- Validates the CHECK constraints 00010 added NOT VALID. VALIDATE scans each
-- table under SHARE UPDATE EXCLUSIVE (reads and writes continue). It lives in
-- its own migration so 00010's ACCESS EXCLUSIVE locks are already released.
SET LOCAL lock_timeout = '5s';
ALTER TABLE messaging.messages VALIDATE CONSTRAINT chk_messages_delete_reason;
ALTER TABLE messaging.uploaded_assets VALIDATE CONSTRAINT chk_uploaded_assets_upload_state;

-- +goose Down
-- Validation has no inverse; 00010's Down drops and recreates the constraints.
SELECT 1;
