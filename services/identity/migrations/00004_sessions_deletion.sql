-- +goose Up
CREATE TABLE identity.user_sessions_audit (
    id                uuid PRIMARY KEY,
    user_id           uuid NOT NULL REFERENCES identity.user_profiles (id) ON DELETE RESTRICT,
    session_hash      bytea NOT NULL,
    device_label      text,
    started_at        timestamptz NOT NULL,
    last_active_at    timestamptz,
    revoked_at        timestamptz,
    revocation_reason text,
    ip_prefix         inet,
    user_agent_hash   bytea,
    created_at        timestamptz NOT NULL DEFAULT now(),
    updated_at        timestamptz NOT NULL DEFAULT now(),
    version           bigint NOT NULL DEFAULT 1,
    CONSTRAINT uq_user_sessions_audit_hash UNIQUE (session_hash),
    CONSTRAINT chk_user_sessions_audit_hash_len CHECK (octet_length(session_hash) = 32)
);

CREATE INDEX idx_user_sessions_audit_user_started
    ON identity.user_sessions_audit (user_id, started_at DESC);

CREATE TABLE identity.account_deletion_requests (
    id              uuid PRIMARY KEY,
    user_id         uuid NOT NULL REFERENCES identity.user_profiles (id) ON DELETE RESTRICT,
    requested_at    timestamptz NOT NULL,
    scheduled_for   timestamptz,
    state           text NOT NULL,
    legal_hold      boolean NOT NULL DEFAULT false,
    processed_at    timestamptz,
    failure_code    text,
    idempotency_key uuid NOT NULL,
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now(),
    version         bigint NOT NULL DEFAULT 1,
    CONSTRAINT uq_account_deletion_idempotency UNIQUE (user_id, idempotency_key),
    CONSTRAINT chk_account_deletion_state CHECK (
        state IN ('REQUESTED', 'SCHEDULED', 'PROCESSING', 'PAUSED_LEGAL_HOLD', 'COMPLETED', 'FAILED')
    )
);

CREATE INDEX idx_account_deletion_due
    ON identity.account_deletion_requests (state, scheduled_for);

-- +goose Down
DROP TABLE IF EXISTS identity.account_deletion_requests;
DROP TABLE IF EXISTS identity.user_sessions_audit;
