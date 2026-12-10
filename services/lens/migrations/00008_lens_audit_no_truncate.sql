-- +goose Up
-- Closes a gap in the append-only rule of lens.audit_events (00006, 00007):
-- row triggers do not fire on TRUNCATE. This statement trigger refuses it with
-- the same function (TG_OP = 'TRUNCATE' never takes the expired-DELETE branch).
-- Known limit: the table owner (lens_migrate) can still ALTER TABLE ... DISABLE
-- TRIGGER; the service connects as lens_app, which owns nothing and holds only
-- SELECT/INSERT/UPDATE/DELETE, so the rule binds the running service.
CREATE TRIGGER trg_audit_events_no_truncate
    BEFORE TRUNCATE ON lens.audit_events
    FOR EACH STATEMENT EXECUTE FUNCTION lens.audit_events_append_only();

-- +goose Down
DROP TRIGGER IF EXISTS trg_audit_events_no_truncate ON lens.audit_events;
