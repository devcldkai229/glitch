-- +goose Up
-- IX-1: member list keyset (community_id, status, joined_at, id)
DROP INDEX IF EXISTS community.idx_community_memberships_community_status;
CREATE INDEX idx_community_memberships_community_status_joined
    ON community.community_memberships (community_id, status, joined_at, id);

-- IX-2: exactly one @everyone / default role per community
CREATE UNIQUE INDEX uq_community_roles_default
    ON community.community_roles (community_id) WHERE is_default;

-- IX-3: channel slug reuse after soft-delete
ALTER TABLE community.channels DROP CONSTRAINT IF EXISTS uq_channels_community_slug;
CREATE UNIQUE INDEX uq_channels_community_slug_live
    ON community.channels (community_id, slug) WHERE state <> 'DELETED';

-- IX-4: owned-communities quota / Identity deletion guard
CREATE INDEX idx_communities_owner
    ON community.communities (owner_user_id) WHERE deleted_at IS NULL;

ALTER TABLE community.communities SET (fillfactor = 90);
ALTER TABLE community.community_memberships SET (fillfactor = 90);

-- +goose Down
ALTER TABLE community.community_memberships RESET (fillfactor);
ALTER TABLE community.communities RESET (fillfactor);

DROP INDEX IF EXISTS community.idx_communities_owner;
DROP INDEX IF EXISTS community.uq_channels_community_slug_live;
ALTER TABLE community.channels
    ADD CONSTRAINT uq_channels_community_slug UNIQUE (community_id, slug);
DROP INDEX IF EXISTS community.uq_community_roles_default;
DROP INDEX IF EXISTS community.idx_community_memberships_community_status_joined;
CREATE INDEX idx_community_memberships_community_status
    ON community.community_memberships (community_id, status);
