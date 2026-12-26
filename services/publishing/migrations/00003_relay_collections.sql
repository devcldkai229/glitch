-- +goose Up
-- Glint signature features (GL-ADR-038 M4): Relay / Remix links, Drop-In
-- CTA, and collections (Collab, Trail). Design §3.3, §3.5.
SET LOCAL lock_timeout = '5s';

-- Relay: a child Glint answers a parent. The link is set at creation and is
-- immutable, so a cycle cannot form; depth is bounded. REMIX may show the
-- parent's media and needs the parent author's allow_remix at read time.
ALTER TABLE publishing.glints
    ADD COLUMN parent_glint_id uuid REFERENCES publishing.glints (id),
    ADD COLUMN root_glint_id   uuid REFERENCES publishing.glints (id),
    ADD COLUMN relay_kind      text,
    ADD COLUMN relay_depth     smallint NOT NULL DEFAULT 0,
    ADD COLUMN allow_remix     boolean NOT NULL DEFAULT false,
    -- Drop-In: a call to action toward a voice room (Live arrives in M5).
    ADD COLUMN cta_type        text,
    ADD COLUMN cta_target_id   uuid,
    ADD CONSTRAINT chk_glints_relay CHECK (
        (parent_glint_id IS NULL AND root_glint_id IS NULL AND relay_kind IS NULL AND relay_depth = 0) OR
        (parent_glint_id IS NOT NULL AND root_glint_id IS NOT NULL AND relay_kind IN ('RELAY', 'REMIX')
            AND relay_depth BETWEEN 1 AND 5 AND parent_glint_id <> id)),
    ADD CONSTRAINT chk_glints_cta CHECK (
        (cta_type IS NULL AND cta_target_id IS NULL) OR
        (cta_type IN ('VOICE_CHANNEL', 'BROADCAST') AND cta_target_id IS NOT NULL));

-- Query: relays of a Glint, newest first (GET /v1/glints/{id}/relays, keyset).
CREATE INDEX idx_glints_parent_published ON publishing.glints (parent_glint_id, published_at DESC, id DESC)
    WHERE parent_glint_id IS NOT NULL AND state = 'PUBLISHED';

-- Collections: COLLAB (owner + invited contributors, owner approves) and
-- TRAIL (owner's curated timeline with milestones). Items keep their own
-- author and ACL; a viewer only ever sees items they may read.
CREATE TABLE publishing.glint_collections (
    id             uuid PRIMARY KEY,
    owner_user_id  uuid NOT NULL,
    kind           text NOT NULL,
    title          text NOT NULL,
    description    text NOT NULL DEFAULT '',
    visibility     text NOT NULL,
    state          text NOT NULL DEFAULT 'ACTIVE',
    created_at     timestamptz NOT NULL DEFAULT now(),
    updated_at     timestamptz NOT NULL DEFAULT now(),
    version        bigint NOT NULL DEFAULT 1,
    CONSTRAINT chk_glint_collections_kind CHECK (kind IN ('COLLAB', 'TRAIL')),
    CONSTRAINT chk_glint_collections_visibility CHECK (visibility IN ('PUBLIC', 'FOLLOWERS', 'ONLY_ME')),
    CONSTRAINT chk_glint_collections_state CHECK (state IN ('ACTIVE', 'DELETED')),
    CONSTRAINT chk_glint_collections_title CHECK (char_length(title) BETWEEN 1 AND 120),
    CONSTRAINT chk_glint_collections_description CHECK (char_length(description) <= 1000)
);
-- Query: a user's collections, newest first.
CREATE INDEX idx_glint_collections_owner ON publishing.glint_collections (owner_user_id, created_at DESC, id DESC)
    WHERE state = 'ACTIVE';

CREATE TABLE publishing.glint_collection_contributors (
    collection_id  uuid NOT NULL REFERENCES publishing.glint_collections (id),
    user_id        uuid NOT NULL,
    state          text NOT NULL,
    invited_by     uuid NOT NULL,
    created_at     timestamptz NOT NULL DEFAULT now(),
    updated_at     timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT pk_glint_collection_contributors PRIMARY KEY (collection_id, user_id),
    CONSTRAINT chk_glint_collection_contributors_state CHECK (state IN ('INVITED', 'ACTIVE', 'LEFT', 'DECLINED'))
);
-- Query: invitations and collaborations of a user.
CREATE INDEX idx_glint_collection_contributors_user ON publishing.glint_collection_contributors (user_id, state);

CREATE TABLE publishing.glint_collection_items (
    collection_id  uuid NOT NULL REFERENCES publishing.glint_collections (id),
    glint_id       uuid NOT NULL REFERENCES publishing.glints (id),
    position       integer NOT NULL,
    state          text NOT NULL,
    added_by       uuid NOT NULL,
    milestone      text,
    created_at     timestamptz NOT NULL DEFAULT now(),
    updated_at     timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT pk_glint_collection_items PRIMARY KEY (collection_id, glint_id),
    CONSTRAINT chk_glint_collection_items_state CHECK (state IN ('PENDING', 'APPROVED')),
    CONSTRAINT chk_glint_collection_items_milestone CHECK (milestone IS NULL OR char_length(milestone) <= 80),
    CONSTRAINT chk_glint_collection_items_position CHECK (position >= 0)
);
-- Query: items of a collection in order (PK serves membership checks).
CREATE INDEX idx_glint_collection_items_order ON publishing.glint_collection_items (collection_id, position, glint_id);

-- +goose Down
DROP TABLE publishing.glint_collection_items;
DROP TABLE publishing.glint_collection_contributors;
DROP TABLE publishing.glint_collections;
DROP INDEX publishing.idx_glints_parent_published;
ALTER TABLE publishing.glints DROP CONSTRAINT chk_glints_cta, DROP CONSTRAINT chk_glints_relay,
    DROP COLUMN cta_target_id, DROP COLUMN cta_type, DROP COLUMN allow_remix, DROP COLUMN relay_depth,
    DROP COLUMN relay_kind, DROP COLUMN root_glint_id, DROP COLUMN parent_glint_id;
