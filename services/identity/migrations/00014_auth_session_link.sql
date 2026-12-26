-- +goose Up
-- Security review 2026-12-06.
-- 1. A device session (user_sessions_audit) records the refresh-token family
--    it was signed in with (access-token claim "sid"). Revoking the session
--    also revokes that family, so "sign out this device / everywhere else"
--    ends the refresh tokens, not only the BFF cookie.
--    Revocation by family uses idx_auth_refresh_family (00011); revoke
--    reasons stay inside chk_auth_refresh_reason (LOGOUT, DISABLED).
-- 2. auth_accounts.notice_sent_at throttles the "account already exists"
--    mail, so repeated register calls cannot mail-bomb an owner.
-- 3. Wrong passwords are counted per (account, source), where source is
--    SHA-256 of the client IP the BFF reports. A source that fails 10 times
--    is locked for 15 minutes. The account-wide limit (50) does not lock the
--    owner out: while it is reached, each source keeps one try. Someone who
--    knows an email can no longer lock its owner out. The purger deletes rows
--    whose window_start is a day old (idx_auth_login_failures_window).
ALTER TABLE identity.user_sessions_audit ADD COLUMN refresh_family_id uuid;
ALTER TABLE identity.auth_accounts ADD COLUMN notice_sent_at timestamptz;

CREATE TABLE identity.auth_login_failures (
    account_id   uuid NOT NULL REFERENCES identity.auth_accounts (id) ON DELETE CASCADE,
    source_hash  bytea NOT NULL,
    failures     integer NOT NULL DEFAULT 0,
    window_start timestamptz NOT NULL,
    locked_until timestamptz,
    CONSTRAINT pk_auth_login_failures PRIMARY KEY (account_id, source_hash),
    CONSTRAINT chk_auth_login_failures_hash_len CHECK (octet_length(source_hash) = 32),
    CONSTRAINT chk_auth_login_failures_failures CHECK (failures >= 0)
);

-- Purge: DELETE ... WHERE (account_id, source_hash) IN (SELECT ... WHERE window_start < $1 LIMIT $2).
CREATE INDEX idx_auth_login_failures_window ON identity.auth_login_failures (window_start);

-- +goose Down
DROP TABLE IF EXISTS identity.auth_login_failures;
ALTER TABLE identity.auth_accounts DROP COLUMN IF EXISTS notice_sent_at;
ALTER TABLE identity.user_sessions_audit DROP COLUMN IF EXISTS refresh_family_id;
