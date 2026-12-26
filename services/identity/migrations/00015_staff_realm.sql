-- +goose Up
-- Staff realm (GL-ADR-068 Proposed, contracts/ops/ops-auth.md): operators of
-- the platform are not user accounts. They have their own accounts, MFA
-- factors, roles and server-side ops sessions here, and their own issuer and
-- signing key in the process. Secrets are never stored in clear: passwords as
-- argon2id (localauth.Hasher), TOTP secrets sealed with AES-256-GCM under a
-- key outside the repo (AUTH_OPS_MFA_KEY_FILE), recovery codes as HMAC-SHA256
-- under a key derived from it and bound to the staff member, session handles
-- and tickets as SHA-256 only.
--
-- Password and lockout live on staff_accounts (one credential per staff
-- member, no external identities), so the "staff_credentials" table of the
-- master design §6.1 is folded into it.

CREATE TABLE identity.staff_accounts (
    id                   uuid PRIMARY KEY,
    email                text NOT NULL,
    email_normalized     text NOT NULL,
    display_name         text NOT NULL,
    status               text NOT NULL DEFAULT 'INVITED',
    password_hash        text,
    password_changed_at  timestamptz,
    -- Wrong passwords and wrong MFA codes, counted together per window. At
    -- the limit the account is locked: a source with failures is refused and
    -- any other source gets one try (staff_login_failures), as for users.
    failed_attempts      integer NOT NULL DEFAULT 0,
    failure_window_start timestamptz,
    locked_until         timestamptz,
    -- The user account of this person, if any (D6): an operator never acts on it.
    linked_user_id       uuid REFERENCES identity.user_profiles (id) ON DELETE SET NULL,
    last_login_at        timestamptz,
    created_at           timestamptz NOT NULL DEFAULT now(),
    updated_at           timestamptz NOT NULL DEFAULT now(),
    version              bigint NOT NULL DEFAULT 1,
    CONSTRAINT uq_staff_accounts_email UNIQUE (email_normalized),
    CONSTRAINT chk_staff_accounts_status CHECK (status IN ('INVITED', 'ACTIVE', 'SUSPENDED', 'DISABLED')),
    CONSTRAINT chk_staff_accounts_display_name CHECK (char_length(display_name) BETWEEN 1 AND 64),
    CONSTRAINT chk_staff_accounts_failed CHECK (failed_attempts >= 0),
    -- Only an invited account may lack a password.
    CONSTRAINT chk_staff_accounts_password CHECK (status = 'INVITED' OR password_hash IS NOT NULL)
);

-- One staff account per user account.
CREATE UNIQUE INDEX uq_staff_accounts_linked_user ON identity.staff_accounts (linked_user_id)
    WHERE linked_user_id IS NOT NULL;

CREATE TABLE identity.staff_mfa_factors (
    id                uuid PRIMARY KEY,
    staff_id          uuid NOT NULL REFERENCES identity.staff_accounts (id),
    kind              text NOT NULL,
    secret_ciphertext bytea,
    -- Highest TOTP time step accepted: a code is never accepted twice.
    last_step         bigint,
    label             text NOT NULL DEFAULT '',
    created_at        timestamptz NOT NULL DEFAULT now(),
    confirmed_at      timestamptz,
    last_used_at      timestamptz,
    revoked_at        timestamptz,
    CONSTRAINT chk_staff_mfa_factors_kind CHECK (kind IN ('TOTP', 'WEBAUTHN')),
    CONSTRAINT chk_staff_mfa_factors_secret CHECK (kind <> 'TOTP' OR secret_ciphertext IS NOT NULL),
    CONSTRAINT chk_staff_mfa_factors_label CHECK (char_length(label) <= 64)
);

-- One live TOTP factor per staff member; also serves the login lookup
--   SELECT … WHERE staff_id = $1 AND kind = 'TOTP' AND revoked_at IS NULL
CREATE UNIQUE INDEX uq_staff_mfa_factors_totp ON identity.staff_mfa_factors (staff_id)
    WHERE kind = 'TOTP' AND revoked_at IS NULL;

CREATE TABLE identity.staff_recovery_codes (
    id         uuid PRIMARY KEY,
    staff_id   uuid NOT NULL REFERENCES identity.staff_accounts (id),
    code_hash  bytea NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    used_at    timestamptz,
    CONSTRAINT uq_staff_recovery_codes_hash UNIQUE (staff_id, code_hash),
    CONSTRAINT chk_staff_recovery_codes_hash_len CHECK (octet_length(code_hash) = 32)
);

-- Check and spend a code: … WHERE staff_id = $1 AND code_hash = $2 AND used_at IS NULL
-- (uq_staff_recovery_codes_hash finds the row); re-enrolment voids the open ones:
--   UPDATE … SET used_at = now() WHERE staff_id = $1 AND used_at IS NULL
CREATE INDEX idx_staff_recovery_codes_open ON identity.staff_recovery_codes (staff_id) WHERE used_at IS NULL;

CREATE TABLE identity.staff_role_assignments (
    id            uuid PRIMARY KEY,
    staff_id      uuid NOT NULL REFERENCES identity.staff_accounts (id),
    role          text NOT NULL,
    scope         text NOT NULL DEFAULT 'global',
    -- NULL only for the owner's bootstrap (identity-cli, audited as SYSTEM).
    granted_by    uuid REFERENCES identity.staff_accounts (id),
    approval_id   uuid,
    expires_at    timestamptz,
    created_at    timestamptz NOT NULL DEFAULT now(),
    revoked_at    timestamptz,
    revoked_by    uuid REFERENCES identity.staff_accounts (id),
    CONSTRAINT chk_staff_role_assignments_role CHECK (role IN (
        'SUPPORT', 'TRUST_SAFETY', 'BILLING_OPS', 'COMMERCE_OPS', 'AI_OPS',
        'PLATFORM_OPS', 'SECURITY_AUDITOR', 'PLATFORM_ADMIN'
    )),
    CONSTRAINT chk_staff_role_assignments_scope CHECK (scope = 'global'),
    CONSTRAINT chk_staff_role_assignments_self CHECK (granted_by IS NULL OR granted_by <> staff_id)
);

-- One live assignment per (staff, role); also serves the roles lookup of
-- login, token and introspection:
--   SELECT role FROM … WHERE staff_id = $1 AND revoked_at IS NULL AND (expires_at IS NULL OR expires_at > now())
CREATE UNIQUE INDEX uq_staff_role_assignments_live ON identity.staff_role_assignments (staff_id, role)
    WHERE revoked_at IS NULL;

CREATE TABLE identity.ops_sessions (
    id            uuid PRIMARY KEY,
    staff_id      uuid NOT NULL REFERENCES identity.staff_accounts (id),
    handle_hash   bytea NOT NULL,
    created_at    timestamptz NOT NULL DEFAULT now(),
    last_seen_at  timestamptz NOT NULL DEFAULT now(),
    expires_at    timestamptz NOT NULL,
    mfa_at        timestamptz NOT NULL,
    auth_time     timestamptz NOT NULL,
    amr           text[] NOT NULL,
    ip_hash       bytea,
    ua_hash       bytea,
    revoked_at    timestamptz,
    revoke_reason text,
    -- Step-up codes tried on this session, reserved before each check and
    -- reset by a right code. At the limit the session is revoked (MFA_FAILED).
    stepup_failures integer NOT NULL DEFAULT 0,
    CONSTRAINT uq_ops_sessions_handle UNIQUE (handle_hash),
    CONSTRAINT chk_ops_sessions_handle_len CHECK (octet_length(handle_hash) = 32),
    CONSTRAINT chk_ops_sessions_revoke_reason CHECK (revoke_reason IS NULL OR revoke_reason IN (
        'LOGOUT', 'ADMIN', 'ROLE_REMOVED', 'STAFF_SUSPENDED', 'STAFF_DISABLED', 'PASSWORD_CHANGED', 'MFA_RESET', 'MFA_FAILED'
    )),
    CONSTRAINT chk_ops_sessions_stepup_failures CHECK (stepup_failures >= 0)
);

-- The index for "every live session of a staff member" (role removed,
-- suspension, MFA reset) comes with those revocations in the approvals migration.

-- One-time tickets: MFA step of a login, invitation, (re-)enrolment.
CREATE TABLE identity.staff_tickets (
    id          uuid PRIMARY KEY,
    staff_id    uuid NOT NULL REFERENCES identity.staff_accounts (id),
    purpose     text NOT NULL,
    ticket_hash bytea NOT NULL,
    attempts    integer NOT NULL DEFAULT 0,
    created_at  timestamptz NOT NULL DEFAULT now(),
    expires_at  timestamptz NOT NULL,
    consumed_at timestamptz,
    CONSTRAINT uq_staff_tickets_hash UNIQUE (ticket_hash),
    CONSTRAINT chk_staff_tickets_hash_len CHECK (octet_length(ticket_hash) = 32),
    CONSTRAINT chk_staff_tickets_purpose CHECK (purpose IN ('MFA_LOGIN', 'INVITE', 'ENROL')),
    CONSTRAINT chk_staff_tickets_attempts CHECK (attempts >= 0)
);

-- Each guess at a ticket is reserved first (attempts below the limit):
--   UPDATE … SET attempts = attempts + 1 WHERE ticket_hash = $1 AND purpose = $2 … RETURNING
-- (uq_staff_tickets_hash). A new ticket voids the open ones of the same purpose:
--   UPDATE … SET consumed_at = now() WHERE staff_id = $1 AND purpose = $2 AND consumed_at IS NULL
CREATE INDEX idx_staff_tickets_open ON identity.staff_tickets (staff_id, purpose) WHERE consumed_at IS NULL;

-- Wrong staff passwords and codes per (staff member, source), as
-- identity.auth_login_failures does for users: a source is refused after 5
-- failures in 15 minutes, or after 1 while the account is locked, so one
-- attacker cannot lock an operator out from every network. source_hash is
-- SHA-256 of the client IP the ops BFF forwards, never the IP. The primary
-- key serves every lookup and the reset on a successful login.
CREATE TABLE identity.staff_login_failures (
    staff_id     uuid NOT NULL REFERENCES identity.staff_accounts (id),
    source_hash  bytea NOT NULL,
    failures     integer NOT NULL,
    window_start timestamptz NOT NULL,
    locked_until timestamptz,
    PRIMARY KEY (staff_id, source_hash),
    CONSTRAINT chk_staff_login_failures_failures CHECK (failures >= 0),
    CONSTRAINT chk_staff_login_failures_source_len CHECK (octet_length(source_hash) = 32)
);

-- +goose Down
DROP TABLE IF EXISTS identity.staff_login_failures;
DROP TABLE IF EXISTS identity.staff_tickets;
DROP TABLE IF EXISTS identity.ops_sessions;
DROP TABLE IF EXISTS identity.staff_role_assignments;
DROP TABLE IF EXISTS identity.staff_recovery_codes;
DROP TABLE IF EXISTS identity.staff_mfa_factors;
DROP TABLE IF EXISTS identity.staff_accounts;
