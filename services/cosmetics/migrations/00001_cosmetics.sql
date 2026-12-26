-- +goose Up
-- Profile cosmetics (GL-ADR-034): catalog with immutable item revisions,
-- per-user grants and inventory, and the GLOBAL loadout (equipped slots).
-- No cross-schema FK: user_id is an Identity user id by contract.

CREATE TABLE cosmetics.collections (
    id             uuid PRIMARY KEY,
    slug           text NOT NULL,
    theme_key      text NOT NULL,
    name_en        text NOT NULL,
    name_vi        text NOT NULL,
    description_en text,
    description_vi text,
    colors         jsonb NOT NULL DEFAULT '[]'::jsonb,
    sort_order     integer NOT NULL DEFAULT 0,
    status         text NOT NULL DEFAULT 'PUBLISHED',
    created_at     timestamptz NOT NULL DEFAULT now(),
    updated_at     timestamptz NOT NULL DEFAULT now(),
    version        bigint NOT NULL DEFAULT 1,
    CONSTRAINT uq_collections_slug UNIQUE (slug),
    CONSTRAINT chk_collections_status CHECK (status IN ('DRAFT', 'PUBLISHED', 'RETIRED'))
);

CREATE TABLE cosmetics.items (
    id               uuid PRIMARY KEY,
    slug             text NOT NULL,
    kind             text NOT NULL,
    collection_id    uuid REFERENCES cosmetics.collections (id),
    rarity           text NOT NULL,
    name_en          text NOT NULL,
    name_vi          text NOT NULL,
    status           text NOT NULL DEFAULT 'PUBLISHED',
    current_revision integer NOT NULL,
    sort_order       integer NOT NULL DEFAULT 0,
    created_at       timestamptz NOT NULL DEFAULT now(),
    updated_at       timestamptz NOT NULL DEFAULT now(),
    version          bigint NOT NULL DEFAULT 1,
    CONSTRAINT uq_items_slug UNIQUE (slug),
    CONSTRAINT chk_items_kind CHECK (kind IN ('AVATAR_DECORATION', 'NAMEPLATE', 'PROFILE_EFFECT', 'PROFILE_FRAME',
                                              'COMMUNITY_ENTRANCE', 'FIRST_MESSAGE_EFFECT')),
    CONSTRAINT chk_items_rarity CHECK (rarity IN ('COMMON', 'RARE', 'EPIC', 'LEGENDARY')),
    -- RETIRED: no longer offered, owners keep using it. REVOKED: kill switch, never rendered.
    CONSTRAINT chk_items_status CHECK (status IN ('DRAFT', 'PUBLISHED', 'RETIRED', 'REVOKED')),
    CONSTRAINT chk_items_revision CHECK (current_revision > 0)
);
-- Catalog page: items of a collection in display order.
CREATE INDEX idx_items_collection_sort ON cosmetics.items (collection_id, sort_order, id);

-- Published revisions are immutable: an equipped slot pins one.
CREATE TABLE cosmetics.item_revisions (
    item_id               uuid NOT NULL REFERENCES cosmetics.items (id),
    revision              integer NOT NULL,
    render_schema_version integer NOT NULL,
    render_spec           jsonb NOT NULL,
    created_at            timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (item_id, revision),
    CONSTRAINT chk_item_revisions_revision CHECK (revision > 0)
);

CREATE TABLE cosmetics.item_slots (
    item_id  uuid NOT NULL REFERENCES cosmetics.items (id),
    slot_key text NOT NULL,
    PRIMARY KEY (item_id, slot_key),
    CONSTRAINT chk_item_slots_slot CHECK (slot_key IN ('avatar.frame', 'avatar.aura', 'nameplate.base', 'profile.effect',
                                                      'profile.frame', 'community.entrance', 'message.first'))
);

CREATE TABLE cosmetics.decorated_sets (
    id            uuid PRIMARY KEY,
    slug          text NOT NULL,
    collection_id uuid REFERENCES cosmetics.collections (id),
    name_en       text NOT NULL,
    name_vi       text NOT NULL,
    status        text NOT NULL DEFAULT 'PUBLISHED',
    sort_order    integer NOT NULL DEFAULT 0,
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now(),
    version       bigint NOT NULL DEFAULT 1,
    CONSTRAINT uq_decorated_sets_slug UNIQUE (slug),
    CONSTRAINT chk_decorated_sets_status CHECK (status IN ('DRAFT', 'PUBLISHED', 'RETIRED'))
);

CREATE TABLE cosmetics.decorated_set_slots (
    set_id   uuid NOT NULL REFERENCES cosmetics.decorated_sets (id),
    slot_key text NOT NULL,
    item_id  uuid NOT NULL REFERENCES cosmetics.items (id),
    PRIMARY KEY (set_id, slot_key)
);

-- Ownership ledger: one row per grant; grant_key makes a grant idempotent
-- (launch gift: launch:{user}:{item}; later order-line + component).
CREATE TABLE cosmetics.grants (
    id          uuid PRIMARY KEY,
    user_id     uuid NOT NULL,
    item_id     uuid NOT NULL REFERENCES cosmetics.items (id),
    source_type text NOT NULL,
    grant_key   text NOT NULL,
    status      text NOT NULL DEFAULT 'ACTIVE',
    valid_from  timestamptz NOT NULL DEFAULT now(),
    expires_at  timestamptz,
    revoked_at  timestamptz,
    reason      text,
    created_at  timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT uq_grants_grant_key UNIQUE (grant_key),
    CONSTRAINT chk_grants_source CHECK (source_type IN ('LAUNCH_GIFT', 'ADMIN', 'ORDER')),
    CONSTRAINT chk_grants_status CHECK (status IN ('ACTIVE', 'REVOKED'))
);
-- Ownership checks on equip: active grants of (user, item).
CREATE INDEX idx_grants_user_item_status ON cosmetics.grants (user_id, item_id, status);

-- Derived from active grants in the same transaction (one row per owned item).
CREATE TABLE cosmetics.inventory (
    user_id     uuid NOT NULL,
    item_id     uuid NOT NULL REFERENCES cosmetics.items (id),
    acquired_at timestamptz NOT NULL DEFAULT now(),
    version     bigint NOT NULL DEFAULT 1,
    PRIMARY KEY (user_id, item_id)
);

CREATE TABLE cosmetics.loadouts (
    id         uuid PRIMARY KEY,
    user_id    uuid NOT NULL,
    scope_type text NOT NULL DEFAULT 'GLOBAL',
    version    bigint NOT NULL DEFAULT 1,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT chk_loadouts_scope CHECK (scope_type IN ('GLOBAL'))
);
-- One global loadout per user (community overrides are a later scope).
CREATE UNIQUE INDEX uq_loadouts_user_global ON cosmetics.loadouts (user_id) WHERE scope_type = 'GLOBAL';

CREATE TABLE cosmetics.equipped_slots (
    loadout_id    uuid NOT NULL REFERENCES cosmetics.loadouts (id),
    slot_key      text NOT NULL,
    item_id       uuid NOT NULL,
    item_revision integer NOT NULL,
    config        jsonb NOT NULL DEFAULT '{}'::jsonb,
    equipped_at   timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (loadout_id, slot_key),
    CONSTRAINT fk_equipped_slots_revision FOREIGN KEY (item_id, item_revision)
        REFERENCES cosmetics.item_revisions (item_id, revision),
    CONSTRAINT chk_equipped_slots_slot CHECK (slot_key IN ('avatar.frame', 'avatar.aura', 'nameplate.base', 'profile.effect',
                                                          'profile.frame', 'community.entrance', 'message.first'))
);
-- Revoke/retire an item: find the loadouts wearing it.
CREATE INDEX idx_equipped_slots_item ON cosmetics.equipped_slots (item_id, item_revision);

CREATE TABLE cosmetics.audit (
    id           uuid PRIMARY KEY,
    user_id      uuid NOT NULL,
    action       text NOT NULL,
    aggregate_id uuid NOT NULL,
    diff         jsonb NOT NULL DEFAULT '{}'::jsonb,
    created_at   timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX idx_audit_user_created ON cosmetics.audit (user_id, created_at DESC);

-- +goose Down
DROP TABLE cosmetics.audit;
DROP TABLE cosmetics.equipped_slots;
DROP TABLE cosmetics.loadouts;
DROP TABLE cosmetics.inventory;
DROP TABLE cosmetics.grants;
DROP TABLE cosmetics.decorated_set_slots;
DROP TABLE cosmetics.decorated_sets;
DROP TABLE cosmetics.item_slots;
DROP TABLE cosmetics.item_revisions;
DROP TABLE cosmetics.items;
DROP TABLE cosmetics.collections;
