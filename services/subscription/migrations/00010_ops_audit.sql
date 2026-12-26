-- +goose Up
-- Operator audit of subscription (GL-ADR-068 Proposed, contracts/ops/ops-audit.md),
-- written by libs/go/platform/opskit. A SUCCEEDED row is written in the same
-- transaction as the change; DENIED and FAILED rows in their own. Never
-- stored: tokens, full emails, card data, message bodies.
--
-- Append-only, kept 365 days: UPDATE and TRUNCATE are refused for every row,
-- DELETE for rows younger than 365 days.
CREATE TABLE subscription.ops_audit (
    id              uuid PRIMARY KEY,
    at              timestamptz NOT NULL DEFAULT now(),
    actor_type      text NOT NULL,
    actor_id        uuid,
    ops_session_id  uuid,
    action          text NOT NULL,
    target_type     text NOT NULL,
    target_id       text,
    reason_code     text,
    reason_note     text,
    case_id         uuid,
    approval_id     uuid,
    breakglass_id   uuid,
    idempotency_key text,
    request_id      text,
    correlation_id  text,
    policy_version  integer NOT NULL,
    outcome         text NOT NULL,
    denied_reason   text,
    details         jsonb NOT NULL DEFAULT '{}'::jsonb,
    CONSTRAINT chk_ops_audit_actor_type CHECK (actor_type IN ('OPERATOR', 'SYSTEM')),
    CONSTRAINT chk_ops_audit_actor CHECK ((actor_type = 'OPERATOR') = (actor_id IS NOT NULL)),
    CONSTRAINT chk_ops_audit_action CHECK (action ~ '^[a-z][a-z_]*\.[a-z][a-z_]*\.[a-z][a-z_]*$' AND length(action) <= 64),
    CONSTRAINT chk_ops_audit_target_type CHECK (target_type ~ '^[a-z_]{1,32}$'),
    CONSTRAINT chk_ops_audit_target_id CHECK (target_id IS NULL OR length(target_id) <= 128),
    CONSTRAINT chk_ops_audit_reason_code CHECK (reason_code IS NULL OR reason_code IN (
        'USER_REQUEST', 'FRAUD', 'POLICY_VIOLATION', 'LEGAL_REQUEST', 'INCIDENT', 'PROVIDER_FAILURE',
        'DATA_CORRECTION', 'ACCESS_CHANGE', 'SECURITY_REVIEW', 'TEST'
    )),
    CONSTRAINT chk_ops_audit_reason_note CHECK (reason_note IS NULL OR char_length(reason_note) <= 500),
    CONSTRAINT chk_ops_audit_idempotency_key CHECK (idempotency_key IS NULL OR length(idempotency_key) <= 128),
    CONSTRAINT chk_ops_audit_request_id CHECK (request_id IS NULL OR length(request_id) <= 64),
    CONSTRAINT chk_ops_audit_correlation_id CHECK (correlation_id IS NULL OR length(correlation_id) <= 64),
    CONSTRAINT chk_ops_audit_outcome CHECK (outcome IN ('SUCCEEDED', 'DENIED', 'FAILED')),
    CONSTRAINT chk_ops_audit_denied_reason CHECK (
        (outcome = 'DENIED') = (denied_reason IS NOT NULL) AND (denied_reason IS NULL OR length(denied_reason) <= 40)
    ),
    CONSTRAINT chk_ops_audit_details_size CHECK (pg_column_size(details) <= 8192)
);

-- Serves retention (DELETE ... WHERE at < now() - interval '365 days' ORDER BY at LIMIT n).
CREATE INDEX idx_ops_audit_at ON subscription.ops_audit (at);
-- One success per operator and Idempotency-Key: a repeated request answers
-- the first run (opskit looks it up by these columns).
CREATE UNIQUE INDEX uq_ops_audit_idempotency ON subscription.ops_audit (actor_id, idempotency_key)
    WHERE outcome = 'SUCCEEDED' AND idempotency_key IS NOT NULL;
-- The approval reconciler asks whether an approved action ran.
CREATE INDEX idx_ops_audit_approval ON subscription.ops_audit (approval_id) WHERE approval_id IS NOT NULL;

-- +goose StatementBegin
CREATE FUNCTION subscription.ops_audit_append_only() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP = 'DELETE' AND OLD.at < now() - interval '365 days' THEN
        RETURN OLD;  -- expired: retention may remove it
    END IF;
    RAISE EXCEPTION 'subscription.ops_audit is append-only (%)', TG_OP USING ERRCODE = 'insufficient_privilege';
END;
$$;
-- +goose StatementEnd

-- The database clock stamps every row, so a writer cannot backdate one.
-- +goose StatementBegin
CREATE FUNCTION subscription.ops_audit_stamp() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    NEW.at := now();
    RETURN NEW;
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER trg_ops_audit_stamp
    BEFORE INSERT ON subscription.ops_audit
    FOR EACH ROW EXECUTE FUNCTION subscription.ops_audit_stamp();

CREATE TRIGGER trg_ops_audit_append_only
    BEFORE UPDATE OR DELETE ON subscription.ops_audit
    FOR EACH ROW EXECUTE FUNCTION subscription.ops_audit_append_only();

CREATE TRIGGER trg_ops_audit_no_truncate
    BEFORE TRUNCATE ON subscription.ops_audit
    FOR EACH STATEMENT EXECUTE FUNCTION subscription.ops_audit_append_only();

-- +goose Down
DROP TABLE IF EXISTS subscription.ops_audit;
DROP FUNCTION IF EXISTS subscription.ops_audit_append_only();
DROP FUNCTION IF EXISTS subscription.ops_audit_stamp();
