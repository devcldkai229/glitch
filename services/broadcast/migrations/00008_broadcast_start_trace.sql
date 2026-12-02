-- The trace of the request that started a generation (GL-ADR-051): the
-- watcher marks the broadcast LIVE seconds later in the background and writes
-- broadcast.started; it continues this trace so the event (and its
-- consumers) join the host's "go live" request. NULL when it was not traced.

-- +goose Up
ALTER TABLE broadcast.broadcasts ADD COLUMN start_trace_parent text;

-- +goose Down
ALTER TABLE broadcast.broadcasts DROP COLUMN IF EXISTS start_trace_parent;
