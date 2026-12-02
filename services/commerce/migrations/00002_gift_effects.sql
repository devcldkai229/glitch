-- +goose Up
-- Flares visuals come from Cosmetics (GL-ADR-042, owner decision 2026-11-29):
-- a gift definition pins one immutable revision of a GIFT_EFFECT item, and a
-- gift send copies that pin so a receipt always replays what was sent. The
-- free-form asset_key / animation_profile pair is replaced.
--
-- Backfill: no definition or send existed before this migration (Commerce had
-- no write path). Refuse loudly rather than invent effect ids if one does.
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM commerce.gift_definitions) OR EXISTS (SELECT 1 FROM commerce.gift_sends) THEN
        RAISE EXCEPTION 'commerce 00002: gift rows exist; map them to Cosmetics gift effects before migrating';
    END IF;
END;
$$;
-- +goose StatementEnd

ALTER TABLE commerce.gift_definitions
    ADD COLUMN name_vi         text NOT NULL,
    ADD COLUMN effect_item_id  uuid NOT NULL,
    ADD COLUMN effect_revision integer NOT NULL,
    ADD CONSTRAINT chk_gift_definitions_effect_revision CHECK (effect_revision > 0),
    DROP COLUMN asset_key,
    DROP COLUMN animation_profile;

ALTER TABLE commerce.gift_sends
    ADD COLUMN effect_item_id  uuid NOT NULL,
    ADD COLUMN effect_revision integer NOT NULL;

-- +goose Down
ALTER TABLE commerce.gift_sends
    DROP COLUMN effect_revision,
    DROP COLUMN effect_item_id;
ALTER TABLE commerce.gift_definitions
    DROP CONSTRAINT chk_gift_definitions_effect_revision,
    DROP COLUMN effect_revision,
    DROP COLUMN effect_item_id,
    DROP COLUMN name_vi,
    ADD COLUMN asset_key text NOT NULL DEFAULT '',
    ADD COLUMN animation_profile text NOT NULL DEFAULT '';
