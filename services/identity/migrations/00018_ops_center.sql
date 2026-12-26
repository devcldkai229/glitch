-- +goose Up
-- Operations center (GL-ADR-068 Proposed): operator actions on user
-- accounts, support cases and runtime flags. Contracts:
-- contracts/ops/identity-ops.md, contracts/ops/platform-ops.md.

-- 1. Why an operator ended a user's refresh families.
ALTER TABLE identity.auth_refresh_tokens DROP CONSTRAINT chk_auth_refresh_reason;
ALTER TABLE identity.auth_refresh_tokens ADD CONSTRAINT chk_auth_refresh_reason CHECK (
    revoke_reason IS NULL OR revoke_reason IN ('LOGOUT', 'REUSE', 'PASSWORD_CHANGED', 'DISABLED', 'SUSPENDED', 'OPERATOR')
);

-- 2. An Idempotency-Key runs one operator action once (the approval and
--    staff routes are single-use through their approval instead).
CREATE UNIQUE INDEX uq_ops_audit_idempotency ON identity.ops_audit (actor_id, idempotency_key)
    WHERE outcome = 'SUCCEEDED' AND idempotency_key IS NOT NULL
      AND (action LIKE 'identity.user.%' OR split_part(action, '.', 1) IN ('case', 'platform', 'ai', 'audit'));

-- 3. Cases: the record that ties an operator's work on one problem together.
--    Written by staff only; never a token, password or message body.
CREATE TABLE identity.ops_cases (
    id          uuid PRIMARY KEY,
    number      bigint GENERATED ALWAYS AS IDENTITY,
    subject     text NOT NULL,
    kind        text NOT NULL,
    status      text NOT NULL DEFAULT 'OPEN',
    priority    text NOT NULL DEFAULT 'P3',
    target_type text,
    target_id   text,
    opened_by   uuid NOT NULL REFERENCES identity.staff_accounts (id),
    assignee_id uuid REFERENCES identity.staff_accounts (id),
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),
    closed_at   timestamptz,
    version     bigint NOT NULL DEFAULT 1,
    CONSTRAINT uq_ops_cases_number UNIQUE (number),
    CONSTRAINT chk_ops_cases_subject CHECK (char_length(subject) BETWEEN 3 AND 200),
    CONSTRAINT chk_ops_cases_kind CHECK (kind IN ('ACCOUNT', 'PAYMENT', 'SAFETY', 'CONTENT', 'COMMERCE', 'AI', 'PLATFORM', 'OTHER')),
    CONSTRAINT chk_ops_cases_status CHECK (status IN ('OPEN', 'IN_PROGRESS', 'WAITING', 'RESOLVED', 'CLOSED')),
    CONSTRAINT chk_ops_cases_priority CHECK (priority IN ('P1', 'P2', 'P3', 'P4')),
    CONSTRAINT chk_ops_cases_target CHECK (
        (target_type IS NULL) = (target_id IS NULL)
        AND (target_type IS NULL OR (target_type ~ '^[a-z_]{1,32}$' AND length(target_id) BETWEEN 1 AND 128))
    ),
    CONSTRAINT chk_ops_cases_closed CHECK ((status IN ('RESOLVED', 'CLOSED')) = (closed_at IS NOT NULL))
);

-- The queue: open cases, newest first (the full list pages on the key):
--   SELECT … WHERE status NOT IN ('RESOLVED', 'CLOSED') [AND id < $1] ORDER BY id DESC LIMIT $2
CREATE INDEX idx_ops_cases_open ON identity.ops_cases (id) WHERE status NOT IN ('RESOLVED', 'CLOSED');

CREATE TABLE identity.ops_case_notes (
    id         uuid PRIMARY KEY,
    case_id    uuid NOT NULL REFERENCES identity.ops_cases (id),
    author_id  uuid NOT NULL REFERENCES identity.staff_accounts (id),
    body       text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT chk_ops_case_notes_body CHECK (char_length(body) BETWEEN 1 AND 4000)
);
-- A case's notes in order: SELECT … WHERE case_id = $1 ORDER BY id
CREATE INDEX idx_ops_case_notes_case ON identity.ops_case_notes (case_id, id);

-- 4. Runtime flags. A row overrides the built-in default of a key known to
--    the code (internal/domain/opsflag). The whole table is small and read
--    at once: GET /internal/v1/ops/flags.
CREATE TABLE identity.ops_flags (
    key        text NOT NULL,
    scope_type text NOT NULL DEFAULT 'global',
    scope_id   text NOT NULL DEFAULT '',
    value      jsonb NOT NULL,
    updated_by uuid NOT NULL REFERENCES identity.staff_accounts (id),
    updated_at timestamptz NOT NULL DEFAULT now(),
    version    bigint NOT NULL DEFAULT 1,
    CONSTRAINT pk_ops_flags PRIMARY KEY (key, scope_type, scope_id),
    CONSTRAINT chk_ops_flags_key CHECK (key ~ '^[a-z][a-z0-9_.]{2,63}$'),
    CONSTRAINT chk_ops_flags_scope CHECK (
        (scope_type = 'global' AND scope_id = '')
        OR (scope_type IN ('community', 'channel') AND scope_id ~ '^[0-9a-f-]{36}$')
    ),
    CONSTRAINT chk_ops_flags_value CHECK (jsonb_typeof(value) IN ('boolean', 'number', 'string') AND pg_column_size(value) <= 512)
);

-- +goose Down
DROP TABLE IF EXISTS identity.ops_flags;
DROP TABLE IF EXISTS identity.ops_case_notes;
DROP TABLE IF EXISTS identity.ops_cases;
DROP INDEX IF EXISTS identity.uq_ops_audit_idempotency;
UPDATE identity.auth_refresh_tokens SET revoke_reason = 'DISABLED' WHERE revoke_reason IN ('SUSPENDED', 'OPERATOR');
ALTER TABLE identity.auth_refresh_tokens DROP CONSTRAINT chk_auth_refresh_reason;
ALTER TABLE identity.auth_refresh_tokens ADD CONSTRAINT chk_auth_refresh_reason CHECK (
    revoke_reason IS NULL OR revoke_reason IN ('LOGOUT', 'REUSE', 'PASSWORD_CHANGED', 'DISABLED')
);
