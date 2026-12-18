-- +goose Up
ALTER TABLE notification.notification_deliveries VALIDATE CONSTRAINT chk_notification_deliveries_transport;

-- +goose Down
SELECT 1;
