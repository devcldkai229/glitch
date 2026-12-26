-- +goose Up
-- Validates 00007's CHECK under SHARE UPDATE EXCLUSIVE (reads and writes continue).
SET LOCAL lock_timeout = '5s';
ALTER TABLE notification.notifications VALIDATE CONSTRAINT chk_notifications_type;

-- +goose Down
SELECT 1;
