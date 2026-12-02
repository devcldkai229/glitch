-- +goose Up
-- Trace through the outbox (GL-ADR-051): the producing request's W3C
-- traceparent, continued by cmd/outbox-relay. NULL for events written
-- outside a request (engagement rollups). Metadata-only change.
SET LOCAL lock_timeout = '5s';
ALTER TABLE publishing.outbox_events ADD COLUMN trace_parent text;

-- +goose Down
ALTER TABLE publishing.outbox_events DROP COLUMN trace_parent;
