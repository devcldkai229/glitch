-- +goose Up
-- Audit retention: 30 days (owner decision, 2026-12-10; docs/observability/
-- security-audit.md §4). Corrects 00006, which refused every DELETE while the
-- policy was open. The rule lives in the database, not only in the janitor:
-- a row younger than 30 days still cannot be deleted by anyone holding the
-- table, and UPDATE stays refused for every row. Keep the interval in step
-- with AUDIT_RETENTION_DAYS in lens/adapters/postgres/store.py.

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION lens.audit_events_append_only() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP = 'DELETE' AND OLD.at < now() - interval '30 days' THEN
        RETURN OLD;  -- expired: retention may remove it
    END IF;
    RAISE EXCEPTION 'lens.audit_events is append-only (%)', TG_OP USING ERRCODE = 'insufficient_privilege';
END;
$$;
-- +goose StatementEnd

-- Serves Store.expire_audit (janitor, hourly), in batches:
--   DELETE FROM lens.audit_events WHERE id IN (
--     SELECT id FROM lens.audit_events WHERE at < now() - make_interval(days => $2) ORDER BY at LIMIT $1)
-- idx_audit_events_channel_id leads with channel_id, so it cannot serve a
-- time cut across channels.
CREATE INDEX idx_audit_events_at ON lens.audit_events (at);

-- +goose Down
DROP INDEX IF EXISTS lens.idx_audit_events_at;
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION lens.audit_events_append_only() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'lens.audit_events is append-only (%)', TG_OP USING ERRCODE = 'insufficient_privilege';
END;
$$;
-- +goose StatementEnd
