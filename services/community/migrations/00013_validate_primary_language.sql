-- +goose Up
ALTER TABLE community.communities VALIDATE CONSTRAINT chk_communities_primary_language;

-- +goose Down
SELECT 1;
