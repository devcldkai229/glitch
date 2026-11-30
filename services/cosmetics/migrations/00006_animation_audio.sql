-- +goose Up
-- Sounds of SVGA gift effects (owner request 2026-11-30): the frame player
-- has no audio, so each embedded MP3 is stored as its own object and listed
-- here with its timing: [{n, start_ms, offset_ms, bytes, object_key}].
ALTER TABLE cosmetics.animation_assets ADD COLUMN audio jsonb NOT NULL DEFAULT '[]'::jsonb;
ALTER TABLE cosmetics.animation_assets ADD CONSTRAINT chk_animation_assets_audio
    CHECK (jsonb_typeof(audio) = 'array' AND jsonb_array_length(audio) <= 8);

-- +goose Down
ALTER TABLE cosmetics.animation_assets DROP CONSTRAINT chk_animation_assets_audio;
ALTER TABLE cosmetics.animation_assets DROP COLUMN audio;
