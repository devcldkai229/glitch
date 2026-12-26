-- +goose Up
ALTER TABLE notification.notifications VALIDATE CONSTRAINT chk_notifications_type;

-- +goose Down
SELECT 1;
