-- +goose Up
-- GL-ADR-065: expired refresh tokens and email codes are deleted in batches by
-- localauth.Purger. Query served:
--   DELETE ... WHERE id IN (SELECT id FROM <table> WHERE expires_at < $1 LIMIT $2)
-- Every refresh adds a row (one per active user per 15 min), so without these
-- indexes each purge batch would scan the whole table.
CREATE INDEX idx_auth_refresh_expires ON identity.auth_refresh_tokens (expires_at);
CREATE INDEX idx_auth_codes_expires ON identity.auth_email_codes (expires_at);

-- +goose Down
DROP INDEX IF EXISTS identity.idx_auth_codes_expires;
DROP INDEX IF EXISTS identity.idx_auth_refresh_expires;
