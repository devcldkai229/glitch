-- +goose Up
-- Stickers and animated emoji. The catalog (packs + stickers) is platform
-- content owned by Messaging: files live in S3 under content-addressed keys
-- (stickers/{sha256}.webp, immutable), PostgreSQL keeps metadata only. A
-- message references at most one sticker and then carries no attachments, so
-- deleting a message never touches the shared sticker files.

CREATE TABLE messaging.sticker_packs (
    id               uuid PRIMARY KEY,
    slug             text NOT NULL,
    name_en          text NOT NULL,
    name_vi          text NOT NULL,
    kind             text NOT NULL,
    category         text NOT NULL,
    source           text NOT NULL,
    license          text NOT NULL,
    attribution      text NOT NULL,
    source_url       text NOT NULL,
    animated         boolean NOT NULL DEFAULT false,
    position         integer NOT NULL DEFAULT 0,
    sticker_count    integer NOT NULL DEFAULT 0,
    tray_sticker_id  uuid,
    state            text NOT NULL DEFAULT 'ACTIVE',
    created_at       timestamptz NOT NULL DEFAULT now(),
    updated_at       timestamptz NOT NULL DEFAULT now(),
    version          bigint NOT NULL DEFAULT 1,
    CONSTRAINT uq_sticker_packs_slug UNIQUE (slug),
    CONSTRAINT chk_sticker_packs_kind CHECK (kind IN ('EMOJI', 'STICKER')),
    CONSTRAINT chk_sticker_packs_source CHECK (source IN ('NOTO', 'MSSGS', 'INBT', 'GLITCH')),
    CONSTRAINT chk_sticker_packs_license CHECK (license IN ('CC-BY-4.0', 'MSSGS-CREDIT', 'GLITCH-ORIGINAL')),
    CONSTRAINT chk_sticker_packs_state CHECK (state IN ('ACTIVE', 'HIDDEN')),
    CONSTRAINT chk_sticker_packs_count CHECK (sticker_count >= 0)
);

CREATE TABLE messaging.stickers (
    id               uuid PRIMARY KEY,
    pack_id          uuid NOT NULL REFERENCES messaging.sticker_packs (id),
    position         integer NOT NULL,
    emoji            text,
    name_en          text NOT NULL,
    name_vi          text NOT NULL,
    -- Lowercase, diacritics-folded EN + VI search words.
    keywords         text[] NOT NULL DEFAULT '{}',
    format           text NOT NULL,
    content_type     text NOT NULL,
    animated         boolean NOT NULL DEFAULT false,
    width            integer NOT NULL,
    height           integer NOT NULL,
    size_bytes       integer NOT NULL,
    object_key       text NOT NULL,
    thumb_object_key text NOT NULL,
    sha256           bytea NOT NULL,
    state            text NOT NULL DEFAULT 'ACTIVE',
    created_at       timestamptz NOT NULL DEFAULT now(),
    updated_at       timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT uq_stickers_pack_position UNIQUE (pack_id, position),
    CONSTRAINT chk_stickers_format CHECK (format IN ('WEBP', 'APNG', 'PNG')),
    CONSTRAINT chk_stickers_state CHECK (state IN ('ACTIVE', 'HIDDEN')),
    CONSTRAINT chk_stickers_dims CHECK (width BETWEEN 16 AND 1024 AND height BETWEEN 16 AND 1024),
    CONSTRAINT chk_stickers_size CHECK (size_bytes BETWEEN 1 AND 5242880),
    CONSTRAINT chk_stickers_sha256 CHECK (octet_length(sha256) = 32)
);
-- Picker search: WHERE keywords && $terms OR name match, ACTIVE only.
CREATE INDEX idx_stickers_keywords ON messaging.stickers USING gin (keywords);

CREATE TABLE messaging.sticker_favorites (
    user_id    uuid NOT NULL,
    sticker_id uuid NOT NULL REFERENCES messaging.stickers (id),
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, sticker_id)
);
-- "My favorites" newest first.
CREATE INDEX idx_sticker_favorites_user_created ON messaging.sticker_favorites (user_id, created_at DESC);

CREATE TABLE messaging.sticker_recents (
    user_id    uuid NOT NULL,
    sticker_id uuid NOT NULL REFERENCES messaging.stickers (id),
    used_at    timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, sticker_id)
);
-- "Recently used" newest first and trimming to the last 30.
CREATE INDEX idx_sticker_recents_user_used ON messaging.sticker_recents (user_id, used_at DESC);

ALTER TABLE messaging.messages
    ADD COLUMN sticker_id uuid REFERENCES messaging.stickers (id);
ALTER TABLE messaging.messages
    ADD CONSTRAINT chk_messages_sticker_no_attachments CHECK (sticker_id IS NULL OR attachments_count = 0);

-- +goose Down
ALTER TABLE messaging.messages DROP CONSTRAINT IF EXISTS chk_messages_sticker_no_attachments;
ALTER TABLE messaging.messages DROP COLUMN IF EXISTS sticker_id;
DROP TABLE IF EXISTS messaging.sticker_recents;
DROP TABLE IF EXISTS messaging.sticker_favorites;
DROP TABLE IF EXISTS messaging.stickers;
DROP TABLE IF EXISTS messaging.sticker_packs;
