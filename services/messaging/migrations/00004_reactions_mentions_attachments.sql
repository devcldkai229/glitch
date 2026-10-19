-- +goose Up
CREATE TABLE messaging.message_reactions (
    id          uuid PRIMARY KEY,
    message_id  uuid NOT NULL REFERENCES messaging.messages (id),
    user_id     uuid NOT NULL,
    emoji_key   varchar(100) NOT NULL,
    active      boolean NOT NULL DEFAULT true,
    reacted_at  timestamptz NOT NULL,
    removed_at  timestamptz,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),
    version     bigint NOT NULL DEFAULT 1,
    CONSTRAINT uq_message_reactions_message_user_emoji UNIQUE (message_id, user_id, emoji_key)
);

CREATE INDEX idx_message_reactions_message_emoji_active
    ON messaging.message_reactions (message_id, emoji_key)
    WHERE active;

CREATE TABLE messaging.message_reaction_counts (
    id                  uuid PRIMARY KEY,
    message_id          uuid NOT NULL REFERENCES messaging.messages (id),
    emoji_key           varchar(100) NOT NULL,
    count               bigint NOT NULL DEFAULT 0,
    projection_version  bigint NOT NULL DEFAULT 0,
    created_at          timestamptz NOT NULL DEFAULT now(),
    updated_at          timestamptz NOT NULL DEFAULT now(),
    version             bigint NOT NULL DEFAULT 1,
    CONSTRAINT uq_message_reaction_counts_message_emoji UNIQUE (message_id, emoji_key),
    CONSTRAINT chk_message_reaction_counts_count CHECK (count >= 0)
);

CREATE TABLE messaging.message_mentions (
    id                 uuid PRIMARY KEY,
    message_id         uuid NOT NULL REFERENCES messaging.messages (id),
    mentioned_user_id  uuid,
    mention_type       text NOT NULL,
    mentioned_role_id  uuid,
    notified_at        timestamptz,
    created_at         timestamptz NOT NULL DEFAULT now(),
    updated_at         timestamptz NOT NULL DEFAULT now(),
    version            bigint NOT NULL DEFAULT 1,
    CONSTRAINT chk_message_mentions_type CHECK (
        mention_type IN ('USER', 'ROLE', 'EVERYONE')
    ),
    CONSTRAINT uq_message_mentions_target UNIQUE NULLS NOT DISTINCT (
        message_id, mention_type, mentioned_user_id, mentioned_role_id
    )
);

CREATE TABLE messaging.uploaded_assets (
    id                 uuid PRIMARY KEY,
    owner_user_id      uuid NOT NULL,
    community_id       uuid NOT NULL,
    object_key         text NOT NULL,
    storage_bucket     text NOT NULL,
    sha256             bytea,
    original_filename  text,
    content_type       text,
    size_bytes         bigint,
    width_px           integer,
    height_px          integer,
    scan_state         text NOT NULL DEFAULT 'PENDING',
    upload_state       text NOT NULL DEFAULT 'INITIATED',
    storage_class      text,
    retention_until    timestamptz,
    deleted_at         timestamptz,
    created_at         timestamptz NOT NULL DEFAULT now(),
    updated_at         timestamptz NOT NULL DEFAULT now(),
    version            bigint NOT NULL DEFAULT 1,
    CONSTRAINT uq_uploaded_assets_storage_object UNIQUE (storage_bucket, object_key),
    CONSTRAINT chk_uploaded_assets_scan_state CHECK (
        scan_state IN ('PENDING', 'CLEAN', 'QUARANTINED', 'FAILED')
    ),
    CONSTRAINT chk_uploaded_assets_upload_state CHECK (
        upload_state IN ('INITIATED', 'UPLOADED', 'FINALIZED', 'ABORTED')
    )
);

CREATE INDEX idx_uploaded_assets_owner_created
    ON messaging.uploaded_assets (owner_user_id, created_at DESC);

CREATE INDEX idx_uploaded_assets_scan_created
    ON messaging.uploaded_assets (scan_state, created_at);

CREATE TABLE messaging.message_attachments (
    id                uuid PRIMARY KEY,
    message_id        uuid NOT NULL REFERENCES messaging.messages (id),
    asset_id          uuid NOT NULL REFERENCES messaging.uploaded_assets (id),
    position          smallint NOT NULL DEFAULT 0,
    filename_snapshot text,
    mime_snapshot     text,
    scan_state        text NOT NULL DEFAULT 'PENDING',
    created_at        timestamptz NOT NULL DEFAULT now(),
    updated_at        timestamptz NOT NULL DEFAULT now(),
    version           bigint NOT NULL DEFAULT 1,
    CONSTRAINT uq_message_attachments_message_asset UNIQUE (message_id, asset_id),
    CONSTRAINT chk_message_attachments_scan_state CHECK (
        scan_state IN ('PENDING', 'CLEAN', 'QUARANTINED', 'FAILED')
    )
);

CREATE INDEX idx_message_attachments_asset_id
    ON messaging.message_attachments (asset_id);

CREATE TABLE messaging.message_pins (
    id                 uuid PRIMARY KEY,
    channel_id         uuid NOT NULL,
    message_id         uuid NOT NULL REFERENCES messaging.messages (id),
    pinned_by_user_id  uuid NOT NULL,
    pinned_at          timestamptz NOT NULL,
    created_at         timestamptz NOT NULL DEFAULT now(),
    updated_at         timestamptz NOT NULL DEFAULT now(),
    version            bigint NOT NULL DEFAULT 1,
    CONSTRAINT uq_message_pins_channel_message UNIQUE (channel_id, message_id)
);

CREATE INDEX idx_message_pins_channel_pinned
    ON messaging.message_pins (channel_id, pinned_at DESC);

-- +goose Down
DROP TABLE IF EXISTS messaging.message_pins;
DROP TABLE IF EXISTS messaging.message_attachments;
DROP TABLE IF EXISTS messaging.uploaded_assets;
DROP TABLE IF EXISTS messaging.message_mentions;
DROP TABLE IF EXISTS messaging.message_reaction_counts;
DROP TABLE IF EXISTS messaging.message_reactions;
