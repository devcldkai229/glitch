-- +goose Up
-- Transparent video gift effects (owner request 2026-11-30): a designer
-- uploads a WebM with an alpha channel; Cosmetics keeps a 540x960 VP9+alpha
-- WebM (object_key; Chrome, Edge, Firefox), a "stacked" H.264 MP4 (colour on
-- top, alpha below; Safari / iOS and native apps draw it with a shader) and a
-- poster PNG. variants: {"mp4": "<object key>", "poster": "<object key>",
-- "duration_ms": n}. Render key: "video/<id>".
ALTER TABLE cosmetics.animation_assets DROP CONSTRAINT chk_animation_assets_format;
ALTER TABLE cosmetics.animation_assets ADD CONSTRAINT chk_animation_assets_format CHECK (format IN ('SVGA', 'VIDEO'));
ALTER TABLE cosmetics.animation_assets ADD COLUMN variants jsonb NOT NULL DEFAULT '{}'::jsonb;

-- +goose Down
ALTER TABLE cosmetics.animation_assets DROP COLUMN IF EXISTS variants;
ALTER TABLE cosmetics.animation_assets DROP CONSTRAINT chk_animation_assets_format;
ALTER TABLE cosmetics.animation_assets ADD CONSTRAINT chk_animation_assets_format CHECK (format IN ('SVGA'));
