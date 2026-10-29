-- +goose Up
CREATE TABLE community.channel_categories (
    id           uuid PRIMARY KEY,
    community_id uuid NOT NULL REFERENCES community.communities (id),
    name         varchar(120) NOT NULL,
    position     numeric(18, 6) NOT NULL,
    state        text NOT NULL,
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now(),
    version      bigint NOT NULL DEFAULT 1,
    CONSTRAINT chk_channel_categories_state CHECK (
        state IN ('ACTIVE', 'ARCHIVED', 'DELETED')
    ),
    CONSTRAINT uq_channel_categories_community_id UNIQUE (community_id, id)
);

CREATE INDEX idx_channel_categories_community_position
    ON community.channel_categories (community_id, position, id);

CREATE TABLE community.channels (
    id                  uuid PRIMARY KEY,
    community_id        uuid NOT NULL REFERENCES community.communities (id),
    category_id         uuid,
    name                varchar(100) NOT NULL,
    slug                varchar(100) NOT NULL,
    channel_type        text NOT NULL,
    visibility          text NOT NULL,
    topic               text,
    position            numeric(18, 6) NOT NULL,
    slowmode_seconds    integer,
    nsfw                boolean NOT NULL DEFAULT false,
    retention_days      integer,
    message_count       bigint NOT NULL DEFAULT 0,
    last_message_id     uuid,
    permission_version  bigint NOT NULL DEFAULT 1,
    state               text NOT NULL,
    archived_at         timestamptz,
    created_at          timestamptz NOT NULL DEFAULT now(),
    updated_at          timestamptz NOT NULL DEFAULT now(),
    version             bigint NOT NULL DEFAULT 1,
    CONSTRAINT chk_channels_channel_type CHECK (
        channel_type IN ('TEXT', 'ANNOUNCEMENT', 'LIVE')
    ),
    CONSTRAINT chk_channels_visibility CHECK (
        visibility IN ('INHERIT', 'PUBLIC', 'PRIVATE')
    ),
    CONSTRAINT chk_channels_state CHECK (
        state IN ('ACTIVE', 'ARCHIVED', 'DELETED')
    ),
    CONSTRAINT uq_channels_community_slug UNIQUE (community_id, slug),
    CONSTRAINT uq_channels_community_id UNIQUE (community_id, id),
    CONSTRAINT fk_channels_category FOREIGN KEY (community_id, category_id)
        REFERENCES community.channel_categories (community_id, id)
);

CREATE INDEX idx_channels_community_category_position
    ON community.channels (community_id, category_id, position, id);

CREATE TABLE community.channel_permission_overrides (
    id              uuid PRIMARY KEY,
    channel_id      uuid NOT NULL,
    community_id    uuid NOT NULL,
    principal_type  text NOT NULL,
    principal_id    uuid NOT NULL,
    allow_bits      bit(128) NOT NULL,
    deny_bits       bit(128) NOT NULL,
    priority        smallint NOT NULL DEFAULT 0,
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now(),
    version         bigint NOT NULL DEFAULT 1,
    CONSTRAINT chk_channel_permission_overrides_principal_type CHECK (
        principal_type IN ('ROLE', 'MEMBER')
    ),
    CONSTRAINT chk_channel_permission_overrides_bits_disjoint CHECK (
        (allow_bits & deny_bits) = B'0'::bit(128)
    ),
    CONSTRAINT uq_channel_permission_overrides_channel_principal UNIQUE (
        channel_id, principal_type, principal_id
    ),
    CONSTRAINT fk_channel_permission_overrides_channel FOREIGN KEY (community_id, channel_id)
        REFERENCES community.channels (community_id, id)
);

CREATE INDEX idx_channel_permission_overrides_community_principal
    ON community.channel_permission_overrides (community_id, principal_type, principal_id);

-- +goose Down
DROP TABLE IF EXISTS community.channel_permission_overrides;
DROP TABLE IF EXISTS community.channels;
DROP TABLE IF EXISTS community.channel_categories;
