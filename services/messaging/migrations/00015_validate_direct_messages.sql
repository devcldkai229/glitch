-- +goose Up
-- Validates the constraints 00014 added NOT VALID. VALIDATE scans each table
-- under SHARE UPDATE EXCLUSIVE (reads and writes continue); it lives in its own
-- migration so 00014's ACCESS EXCLUSIVE locks are already released.
SET LOCAL lock_timeout = '5s';
ALTER TABLE messaging.messages VALIDATE CONSTRAINT fk_messages_direct_conversation;
ALTER TABLE messaging.messages VALIDATE CONSTRAINT chk_messages_scope;
ALTER TABLE messaging.uploaded_assets VALIDATE CONSTRAINT fk_uploaded_assets_direct_conversation;
ALTER TABLE messaging.uploaded_assets VALIDATE CONSTRAINT chk_uploaded_assets_scope;

-- +goose Down
-- Validation has no inverse; 00014's Down drops the constraints.
SELECT 1;
