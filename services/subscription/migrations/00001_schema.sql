-- +goose Up
CREATE SCHEMA IF NOT EXISTS subscription;

-- +goose Down
-- Do not DROP SCHEMA CASCADE: goose version table lives in this schema.
