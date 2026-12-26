-- +goose Up
-- Validates 00009's NOT VALID constraints (SHARE UPDATE EXCLUSIVE: reads and
-- writes continue).
SET LOCAL lock_timeout = '5s';
ALTER TABLE community.channels VALIDATE CONSTRAINT chk_channels_channel_type_v2;
ALTER TABLE community.channels VALIDATE CONSTRAINT chk_channels_user_limit;

-- +goose Down
SELECT 1;
