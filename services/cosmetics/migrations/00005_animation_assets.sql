-- +goose Up
-- SVGA animations for Live gift effects (owner request 2026-11-30). Kept apart
-- from cosmetics.assets: those are PNG sprite sheets (<= 4 MB, frame grid);
-- an SVGA is a self-contained vector + bitmap movie (<= 16 MB). Bytes live in
-- LocalStack S3 under object_key (content addressed by sha256); this row is
-- the checked metadata. Render key: "svga/<id>".
CREATE TABLE cosmetics.animation_assets (
    id             uuid PRIMARY KEY,
    owner_id       uuid NOT NULL,
    name           text NOT NULL,
    format         text NOT NULL,
    content_sha256 bytea NOT NULL,
    object_key     text NOT NULL,
    bytes          bigint NOT NULL,
    width          integer NOT NULL,
    height         integer NOT NULL,
    fps            integer NOT NULL,
    frames         integer NOT NULL,
    has_audio      boolean NOT NULL DEFAULT false,
    license        text NOT NULL,
    attribution    text,
    state          text NOT NULL DEFAULT 'READY',
    created_at     timestamptz NOT NULL DEFAULT now(),
    updated_at     timestamptz NOT NULL DEFAULT now(),
    version        bigint NOT NULL DEFAULT 1,
    CONSTRAINT uq_animation_assets_content UNIQUE (content_sha256),
    CONSTRAINT chk_animation_assets_format CHECK (format IN ('SVGA')),
    CONSTRAINT chk_animation_assets_bytes CHECK (bytes > 0 AND bytes <= 16777216),
    CONSTRAINT chk_animation_assets_size CHECK (width BETWEEN 1 AND 4096 AND height BETWEEN 1 AND 4096),
    CONSTRAINT chk_animation_assets_timing CHECK (fps BETWEEN 1 AND 60 AND frames BETWEEN 1 AND 3600),
    CONSTRAINT chk_animation_assets_license CHECK (license IN ('CC0', 'CC-BY', 'OWN', 'LICENSED')),
    CONSTRAINT chk_animation_assets_state CHECK (state IN ('READY', 'RETIRED'))
);
-- Designer library: GET /v1/designer/animations ... WHERE state = 'READY' ORDER BY created_at DESC, id DESC.
CREATE INDEX idx_animation_assets_state_created ON cosmetics.animation_assets (state, created_at DESC, id DESC);

-- +goose Down
DROP TABLE IF EXISTS cosmetics.animation_assets;
