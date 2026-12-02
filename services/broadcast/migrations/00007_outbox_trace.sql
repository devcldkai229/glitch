-- Trace context through the outbox (GL-ADR-051): the W3C traceparent of the
-- request that wrote the event, so the relay's publish span and the
-- consumer's span join the same trace. NULL when the request was not traced.

-- +goose Up
ALTER TABLE broadcast.outbox_events ADD COLUMN trace_parent text;

-- +goose Down
ALTER TABLE broadcast.outbox_events DROP COLUMN IF EXISTS trace_parent;
