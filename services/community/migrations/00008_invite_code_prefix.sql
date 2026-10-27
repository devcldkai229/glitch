-- +goose Up
-- D6: store 4-char prefix for list recognition; raw code never persisted.
ALTER TABLE community.community_invites
    ADD COLUMN code_prefix text NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE community.community_invites
    DROP COLUMN code_prefix;
