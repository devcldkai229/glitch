-- +goose Up
-- Four-eyes approvals of T3 operator actions (GL-ADR-068 Proposed,
-- contracts/ops/ops-approvals.md). Identity holds the record; the owning
-- service claims it, executes the action and completes it. The parameters
-- themselves are not kept: only their SHA-256 (params_hash) and a display
-- summary of allow-listed keys (no personal data; emails masked).
CREATE TABLE identity.ops_approvals (
    id             uuid PRIMARY KEY,
    domain         text NOT NULL,
    action         text NOT NULL,
    target_ref     text NOT NULL,
    params_hash    text NOT NULL,
    params_summary jsonb NOT NULL DEFAULT '{}'::jsonb,
    requester_id   uuid NOT NULL REFERENCES identity.staff_accounts (id),
    reason_code    text NOT NULL,
    reason_note    text,
    case_id        uuid,
    status         text NOT NULL DEFAULT 'PENDING',
    approver_id    uuid REFERENCES identity.staff_accounts (id),
    decision_note  text,
    decided_at     timestamptz,
    claimed_at     timestamptz,
    executing_service text,
    completed_at   timestamptz,
    audit_id       uuid,
    created_at     timestamptz NOT NULL DEFAULT now(),
    expires_at     timestamptz NOT NULL,
    updated_at     timestamptz NOT NULL DEFAULT now(),
    version        bigint NOT NULL DEFAULT 1,
    CONSTRAINT chk_ops_approvals_status CHECK (status IN (
        'PENDING', 'APPROVED', 'REJECTED', 'EXPIRED', 'CANCELLED', 'EXECUTING', 'EXECUTED', 'EXECUTION_FAILED'
    )),
    CONSTRAINT chk_ops_approvals_domain CHECK (domain ~ '^[a-z][a-z_]{0,31}$'),
    CONSTRAINT chk_ops_approvals_action CHECK (action ~ '^[a-z][a-z_]*\.[a-z][a-z_]*\.[a-z][a-z_]*$' AND length(action) <= 64
        AND split_part(action, '.', 1) = domain),
    CONSTRAINT chk_ops_approvals_target_ref CHECK (target_ref ~ '^[a-z_]{1,32}:[A-Za-z0-9._@*-]{1,128}$'),
    CONSTRAINT chk_ops_approvals_params_hash CHECK (params_hash ~ '^[0-9a-f]{64}$'),
    CONSTRAINT chk_ops_approvals_summary_size CHECK (pg_column_size(params_summary) <= 2048),
    CONSTRAINT chk_ops_approvals_reason_code CHECK (reason_code IN (
        'USER_REQUEST', 'FRAUD', 'POLICY_VIOLATION', 'LEGAL_REQUEST', 'INCIDENT', 'PROVIDER_FAILURE',
        'DATA_CORRECTION', 'ACCESS_CHANGE', 'SECURITY_REVIEW', 'TEST'
    )),
    CONSTRAINT chk_ops_approvals_reason_note CHECK (reason_note IS NULL OR char_length(reason_note) <= 500),
    CONSTRAINT chk_ops_approvals_decision_note CHECK (decision_note IS NULL OR char_length(decision_note) <= 500),
    -- Four eyes, always: the approver is never the requester.
    CONSTRAINT chk_ops_approvals_four_eyes CHECK (approver_id IS NULL OR approver_id <> requester_id),
    -- A decided approval names its approver; a pending one names none.
    CONSTRAINT chk_ops_approvals_decided CHECK (
        (status IN ('PENDING', 'CANCELLED') AND approver_id IS NULL)
        OR (status = 'EXPIRED')
        OR (status IN ('APPROVED', 'REJECTED', 'EXECUTING', 'EXECUTED', 'EXECUTION_FAILED') AND approver_id IS NOT NULL AND decided_at IS NOT NULL)
    ),
    CONSTRAINT chk_ops_approvals_claimed CHECK (
        status NOT IN ('EXECUTING', 'EXECUTED', 'EXECUTION_FAILED') OR (claimed_at IS NOT NULL AND executing_service IS NOT NULL)
    ),
    CONSTRAINT chk_ops_approvals_approver CHECK ((approver_id IS NULL) = (decided_at IS NULL)),
    CONSTRAINT chk_ops_approvals_completed CHECK (
        (status NOT IN ('EXECUTED', 'EXECUTION_FAILED') OR completed_at IS NOT NULL)
        AND (status <> 'EXECUTED' OR audit_id IS NOT NULL)
    ),
    CONSTRAINT chk_ops_approvals_expires CHECK (expires_at > created_at)
);

-- The list itself pages on the primary key (UUIDv7, newest first) and filters.
-- The cap on open approvals, on every create:
--   SELECT count(*) … WHERE requester_id = $1 AND status = 'PENDING'
CREATE INDEX idx_ops_approvals_requester ON identity.ops_approvals (requester_id) WHERE status = 'PENDING';
-- Expiry pass and the pending gauge (each minute):
--   UPDATE … SET status = 'EXPIRED' WHERE status IN ('PENDING', 'APPROVED') AND expires_at <= $1
--   SELECT domain, count(*), min(created_at) … WHERE status = 'PENDING' GROUP BY domain
CREATE INDEX idx_ops_approvals_open ON identity.ops_approvals (expires_at) WHERE status IN ('PENDING', 'APPROVED');
-- Reconciler of claims that were never completed:
--   … WHERE status = 'EXECUTING' AND claimed_at < $1 ORDER BY claimed_at LIMIT $n
CREATE INDEX idx_ops_approvals_executing ON identity.ops_approvals (claimed_at) WHERE status = 'EXECUTING';

-- Every session of a staff member: revoked together when a role is removed,
-- the account is suspended or disabled, or MFA is reset, and listed newest
-- first by GET /ops/v1/staff/{id}/sessions:
--   UPDATE identity.ops_sessions … WHERE staff_id = $1 AND revoked_at IS NULL
--   SELECT … WHERE staff_id = $1 ORDER BY created_at DESC LIMIT 50
CREATE INDEX idx_ops_sessions_staff ON identity.ops_sessions (staff_id, created_at DESC);

-- Role history of one staff member (GET /ops/v1/staff/{id}):
--   SELECT … FROM identity.staff_role_assignments WHERE staff_id = $1 ORDER BY created_at DESC LIMIT 100
CREATE INDEX idx_staff_role_assignments_staff ON identity.staff_role_assignments (staff_id, created_at DESC);

-- Local reconciliation of Identity's own executions, and the internal
-- lookup GET /internal/v1/ops/audit/by-approval/{id}:
--   SELECT id FROM identity.ops_audit WHERE approval_id = $1 AND outcome = 'SUCCEEDED' LIMIT 1
CREATE INDEX idx_ops_audit_approval ON identity.ops_audit (approval_id) WHERE approval_id IS NOT NULL;

-- An invitation may be withdrawn (INVITED to DISABLED) before the invitee
-- chose a password. Widening only: the previous rule stays valid for old rows.
ALTER TABLE identity.staff_accounts DROP CONSTRAINT chk_staff_accounts_password;
ALTER TABLE identity.staff_accounts ADD CONSTRAINT chk_staff_accounts_password
    CHECK (status IN ('INVITED', 'DISABLED') OR password_hash IS NOT NULL);

-- +goose Down
ALTER TABLE identity.staff_accounts DROP CONSTRAINT chk_staff_accounts_password;
ALTER TABLE identity.staff_accounts ADD CONSTRAINT chk_staff_accounts_password
    CHECK (status = 'INVITED' OR password_hash IS NOT NULL) NOT VALID;
DROP INDEX IF EXISTS identity.idx_ops_audit_approval;
DROP INDEX IF EXISTS identity.idx_staff_role_assignments_staff;
DROP INDEX IF EXISTS identity.idx_ops_sessions_staff;
DROP TABLE IF EXISTS identity.ops_approvals;
