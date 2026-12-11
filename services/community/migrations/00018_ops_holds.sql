-- +goose Up
-- Platform moderation of a community (GL-ADR-068). A takedown archives it
-- and the owner cannot restore it while ops_hold_at is set; a delisting
-- makes it UNLISTED and it cannot become PUBLIC while ops_delisted_at is
-- set. The CHECKs hold whatever code path writes the row.
ALTER TABLE community.communities
    ADD COLUMN ops_hold_at timestamptz,
    ADD COLUMN ops_hold_prev_state text,
    ADD COLUMN ops_delisted_at timestamptz,
    ADD CONSTRAINT chk_communities_ops_hold CHECK (ops_hold_at IS NULL OR state <> 'ACTIVE') NOT VALID,
    ADD CONSTRAINT chk_communities_ops_delisted CHECK (ops_delisted_at IS NULL OR visibility <> 'PUBLIC') NOT VALID;
ALTER TABLE community.communities VALIDATE CONSTRAINT chk_communities_ops_hold;
ALTER TABLE community.communities VALIDATE CONSTRAINT chk_communities_ops_delisted;

-- +goose Down
ALTER TABLE community.communities
    DROP CONSTRAINT chk_communities_ops_hold,
    DROP CONSTRAINT chk_communities_ops_delisted,
    DROP COLUMN ops_hold_at,
    DROP COLUMN ops_hold_prev_state,
    DROP COLUMN ops_delisted_at;
