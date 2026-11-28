-- +goose Up
-- Designer Studio (GL-ADR-035): a platform "designer" role owned by Cosmetics,
-- an asset library (sprite sheets in LocalStack S3, metadata here), designer
-- authored items / collections / packs, and list prices on packs.
-- No cross-schema FK: user ids are Identity ids by contract.

-- Who may author cosmetics. Granted by the local admin tool (tools/cosmetics-designer.mjs).
CREATE TABLE cosmetics.designers (
    user_id    uuid PRIMARY KEY,
    granted_by text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    revoked_at timestamptz
);

-- One uploaded sprite sheet. Bytes live in S3 under object_key (content
-- addressed by the PNG's sha256); sheet is the compact frame manifest
-- {w,h,pivot,loop,frames:[[x,y,ms]]} the web renderer reads.
CREATE TABLE cosmetics.assets (
    id           uuid PRIMARY KEY,
    owner_id     uuid NOT NULL,
    name         text NOT NULL,
    family       text NOT NULL,
    png_sha256   bytea NOT NULL,
    content_hash bytea NOT NULL,
    object_key   text NOT NULL,
    bytes        bigint NOT NULL,
    width        integer NOT NULL,
    height       integer NOT NULL,
    frame_w      integer NOT NULL,
    frame_h      integer NOT NULL,
    frame_count  integer NOT NULL,
    loop         boolean NOT NULL,
    sheet        jsonb NOT NULL,
    source_path  text,
    license      text NOT NULL,
    attribution  text,
    state        text NOT NULL DEFAULT 'READY',
    created_at   timestamptz NOT NULL DEFAULT now(),
    -- Same PNG + same frame manifest = same asset (re-importing a folder is idempotent).
    CONSTRAINT uq_assets_content_hash UNIQUE (content_hash),
    CONSTRAINT chk_assets_license CHECK (license IN ('CC0', 'CC-BY', 'OWN', 'LICENSED')),
    CONSTRAINT chk_assets_state CHECK (state IN ('READY', 'RETIRED')),
    CONSTRAINT chk_assets_bytes CHECK (bytes > 0 AND bytes <= 4194304),
    CONSTRAINT chk_assets_frames CHECK (frame_count BETWEEN 1 AND 512)
);
-- Library page: GET /v1/designer/assets ... WHERE state = 'READY' ORDER BY created_at DESC, id DESC (keyset).
CREATE INDEX idx_assets_state_created ON cosmetics.assets (state, created_at DESC, id DESC);

-- Designer-authored rows live next to the embedded launch catalog; origin
-- keeps the catalog sync from ever touching them (designer slugs start "dz-").
ALTER TABLE cosmetics.collections
    ADD COLUMN origin text NOT NULL DEFAULT 'CATALOG',
    ADD COLUMN created_by uuid,
    ADD CONSTRAINT chk_collections_origin CHECK (origin IN ('CATALOG', 'DESIGNER'));
ALTER TABLE cosmetics.items
    ADD COLUMN origin text NOT NULL DEFAULT 'CATALOG',
    ADD COLUMN created_by uuid,
    ADD CONSTRAINT chk_items_origin CHECK (origin IN ('CATALOG', 'DESIGNER'));
-- Packs carry an optional list price (minor units, like Subscription). NULL or 0 = free.
ALTER TABLE cosmetics.decorated_sets
    ADD COLUMN origin text NOT NULL DEFAULT 'CATALOG',
    ADD COLUMN created_by uuid,
    ADD COLUMN description_en text,
    ADD COLUMN description_vi text,
    ADD COLUMN price_minor bigint,
    ADD COLUMN currency text,
    ADD CONSTRAINT chk_decorated_sets_origin CHECK (origin IN ('CATALOG', 'DESIGNER')),
    ADD CONSTRAINT chk_decorated_sets_price CHECK (
        (price_minor IS NULL AND currency IS NULL)
        OR (price_minor BETWEEN 0 AND 100000000 AND currency IN ('USD', 'VND')));

-- Designer workspace: every designer-authored item, newest edit first.
CREATE INDEX idx_items_designer_updated ON cosmetics.items (updated_at DESC, id) WHERE origin = 'DESIGNER';
-- Asset visibility check: is this asset used by a published item revision?
-- (... WHERE r.render_spec->>'asset' = 'asset/<id>')
CREATE INDEX idx_item_revisions_asset ON cosmetics.item_revisions ((render_spec ->> 'asset'));

-- Audit rows written by a designer action have the designer as user_id.

-- +goose Down
DROP INDEX cosmetics.idx_item_revisions_asset;
DROP INDEX cosmetics.idx_items_designer_updated;
ALTER TABLE cosmetics.decorated_sets
    DROP CONSTRAINT chk_decorated_sets_price,
    DROP CONSTRAINT chk_decorated_sets_origin,
    DROP COLUMN currency,
    DROP COLUMN price_minor,
    DROP COLUMN description_vi,
    DROP COLUMN description_en,
    DROP COLUMN created_by,
    DROP COLUMN origin;
ALTER TABLE cosmetics.items DROP CONSTRAINT chk_items_origin, DROP COLUMN created_by, DROP COLUMN origin;
ALTER TABLE cosmetics.collections DROP CONSTRAINT chk_collections_origin, DROP COLUMN created_by, DROP COLUMN origin;
DROP TABLE cosmetics.assets;
DROP TABLE cosmetics.designers;
