-- +goose Up
-- Validates 00016's NOT VALID constraints (SHARE UPDATE EXCLUSIVE: reads and
-- writes continue). chk_threads_scope keeps every community thread's
-- community_id set now that the column is nullable.
SET LOCAL lock_timeout = '5s';
ALTER TABLE messaging.messages VALIDATE CONSTRAINT chk_messages_scope;
ALTER TABLE messaging.threads VALIDATE CONSTRAINT fk_threads_direct_conversation;
ALTER TABLE messaging.threads VALIDATE CONSTRAINT chk_threads_scope;

-- +goose Down
SELECT 1;
