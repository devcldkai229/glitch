-- +goose Up
CREATE SCHEMA IF NOT EXISTS identity;

-- +goose Down
-- Do not DROP SCHEMA CASCADE: goose version table lives in this schema.
-- Object objects are dropped by later migrations' Down steps.
