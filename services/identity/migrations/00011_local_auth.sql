-- +goose Up
-- GL-ADR-065: Identity issues its own tokens; AWS Cognito is retired.
-- auth_accounts.id is the token subject (user_profiles.oidc_subject). Accounts
-- migrated from Cognito keep their old Cognito sub as id, so profiles only
-- change oidc_issuer.

CREATE TABLE identity.auth_accounts (
    id                  uuid PRIMARY KEY,
    email               text NOT NULL,
    email_normalized    text NOT NULL,
    password_hash       text,
    password_changed_at timestamptz,
    email_verified_at   timestamptz,
    status              text NOT NULL DEFAULT 'ACTIVE',
    failed_logins       integer NOT NULL DEFAULT 0,
    locked_until        timestamptz,
    created_at          timestamptz NOT NULL DEFAULT now(),
    updated_at          timestamptz NOT NULL DEFAULT now(),
    version             bigint NOT NULL DEFAULT 1,
    CONSTRAINT chk_auth_accounts_status CHECK (status IN ('ACTIVE', 'DISABLED')),
    CONSTRAINT chk_auth_accounts_failed CHECK (failed_logins >= 0),
    CONSTRAINT uq_auth_accounts_email UNIQUE (email_normalized)
);

CREATE TABLE identity.auth_external_identities (
    provider         text NOT NULL,
    provider_subject text NOT NULL,
    account_id       uuid NOT NULL REFERENCES identity.auth_accounts (id) ON DELETE CASCADE,
    email            text,
    created_at       timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT chk_auth_external_provider CHECK (provider IN ('google')),
    PRIMARY KEY (provider, provider_subject)
);

-- Serves "unlink/list providers of an account" and the FK cascade.
CREATE INDEX idx_auth_external_account ON identity.auth_external_identities (account_id);

-- Refresh tokens: only the SHA-256 of the opaque token is stored.
CREATE TABLE identity.auth_refresh_tokens (
    id            uuid PRIMARY KEY,
    account_id    uuid NOT NULL REFERENCES identity.auth_accounts (id) ON DELETE CASCADE,
    family_id     uuid NOT NULL,
    token_hash    bytea NOT NULL,
    auth_time     timestamptz NOT NULL,
    issued_at     timestamptz NOT NULL DEFAULT now(),
    expires_at    timestamptz NOT NULL,
    rotated_at    timestamptz,
    revoked_at    timestamptz,
    revoke_reason text,
    CONSTRAINT uq_auth_refresh_hash UNIQUE (token_hash),
    CONSTRAINT chk_auth_refresh_reason CHECK (
        revoke_reason IS NULL OR revoke_reason IN ('LOGOUT', 'REUSE', 'PASSWORD_CHANGED', 'DISABLED')
    )
);

-- Revoke a family (logout, reuse) and revoke all live tokens of an account (password change).
CREATE INDEX idx_auth_refresh_family ON identity.auth_refresh_tokens (family_id) WHERE revoked_at IS NULL;
CREATE INDEX idx_auth_refresh_account_live ON identity.auth_refresh_tokens (account_id) WHERE revoked_at IS NULL;

-- One-time email codes (verification, password reset); only a hash is stored.
CREATE TABLE identity.auth_email_codes (
    id          uuid PRIMARY KEY,
    account_id  uuid NOT NULL REFERENCES identity.auth_accounts (id) ON DELETE CASCADE,
    purpose     text NOT NULL,
    code_hash   bytea NOT NULL,
    attempts    integer NOT NULL DEFAULT 0,
    created_at  timestamptz NOT NULL DEFAULT now(),
    expires_at  timestamptz NOT NULL,
    consumed_at timestamptz,
    CONSTRAINT chk_auth_codes_purpose CHECK (purpose IN ('VERIFY_EMAIL', 'RESET_PASSWORD')),
    CONSTRAINT chk_auth_codes_attempts CHECK (attempts >= 0)
);

-- Latest open code of an account for a purpose (verify, resend throttle).
CREATE INDEX idx_auth_codes_open ON identity.auth_email_codes (account_id, purpose, created_at DESC)
    WHERE consumed_at IS NULL;

-- +goose Down
DROP TABLE IF EXISTS identity.auth_email_codes;
DROP TABLE IF EXISTS identity.auth_refresh_tokens;
DROP TABLE IF EXISTS identity.auth_external_identities;
DROP TABLE IF EXISTS identity.auth_accounts;
