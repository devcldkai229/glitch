-- +goose Up
-- GL-ADR-065 security fix: a verification code belongs to one registration.
-- Register returns a random ticket to the client that registered; only its
-- SHA-256 is stored on the VERIFY_EMAIL code (resends copy it). Verifying
-- needs code + ticket, so someone who re-registers an unverified email with
-- their own password cannot have the owner of the inbox verify that password.
-- NULL for reset codes and for verification codes issued before this column.
ALTER TABLE identity.auth_email_codes ADD COLUMN binding_hash bytea;

-- +goose Down
ALTER TABLE identity.auth_email_codes DROP COLUMN IF EXISTS binding_hash;
