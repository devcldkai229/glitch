-- +goose Up
-- Lens audit trail (docs/observability/security-audit.md, GL-ADR-061): who
-- turned Lens on or off in a channel, connected or removed a source, asked for
-- a sync, and when the system revoked or purged one. Each row is written in
-- the same transaction as the change it records, so a change without its audit
-- row cannot commit. Never stored: titles, file names, URLs beyond the host,
-- question text, tokens. Cross-context ids (channel, community, user) are
-- plain ids, as everywhere in this schema.
--
-- Append-only: UPDATE and DELETE are refused. Retention is an open product
-- decision (docs/observability/security-audit.md §4, owner): until it is
-- made, rows are kept; a retention rule comes as a new migration that
-- replaces the trigger function.
CREATE TABLE lens.audit_events (
    id            uuid        PRIMARY KEY,
    at            timestamptz NOT NULL DEFAULT now(),
    community_id  uuid        NOT NULL,
    channel_id    uuid        NOT NULL,
    actor_type    text        NOT NULL,
    actor_id      uuid,
    action        text        NOT NULL,
    target_type   text        NOT NULL,
    target_id     uuid,
    reason        text,
    request_id    text,
    details       jsonb       NOT NULL DEFAULT '{}'::jsonb,
    CONSTRAINT chk_audit_events_actor_type CHECK (actor_type IN ('USER', 'SYSTEM')),
    -- A user action names its user; a system action names none.
    CONSTRAINT chk_audit_events_actor CHECK ((actor_type = 'USER') = (actor_id IS NOT NULL)),
    CONSTRAINT chk_audit_events_action CHECK (action IN (
        'LENS_ENABLED', 'LENS_DISABLED', 'SETTINGS_CHANGED',
        'SOURCE_ADDED', 'SOURCE_REMOVED', 'SOURCE_REVOKED', 'SOURCE_PURGED', 'SYNC_REQUESTED'
    )),
    CONSTRAINT chk_audit_events_target_type CHECK (target_type IN ('CHANNEL', 'SOURCE')),
    CONSTRAINT chk_audit_events_reason CHECK (reason IS NULL OR length(reason) <= 40),
    CONSTRAINT chk_audit_events_request_id CHECK (request_id IS NULL OR length(request_id) <= 64)
);

-- Serves Store.list_audit (GET /v1/channels/{id}/lens/audit), newest first:
--   SELECT … FROM lens.audit_events WHERE channel_id = $1 AND ($2 IS NULL OR id < $2)
--   ORDER BY id DESC LIMIT $3
-- ids are UUIDv7, so id order is time order and the cursor is the last id.
CREATE INDEX idx_audit_events_channel_id ON lens.audit_events (channel_id, id DESC);

-- +goose StatementBegin
CREATE FUNCTION lens.audit_events_append_only() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'lens.audit_events is append-only (%)', TG_OP USING ERRCODE = 'insufficient_privilege';
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER trg_audit_events_append_only
    BEFORE UPDATE OR DELETE ON lens.audit_events
    FOR EACH ROW EXECUTE FUNCTION lens.audit_events_append_only();

-- +goose Down
DROP TRIGGER IF EXISTS trg_audit_events_append_only ON lens.audit_events;
DROP FUNCTION IF EXISTS lens.audit_events_append_only();
DROP TABLE IF EXISTS lens.audit_events;
