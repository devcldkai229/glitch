-- +goose Up
-- Live gift effects (GL-ADR-042, owner decision 2026-11-29): a Flares gift is
-- drawn by a Cosmetics item of kind GIFT_EFFECT. Commerce pins (item_id,
-- revision); published revisions stay immutable, so a receipt always replays
-- the effect it was sent with. Gift effects are never equipped (no slot) and
-- never appear in the shop catalog.
ALTER TABLE cosmetics.items
    DROP CONSTRAINT chk_items_kind,
    ADD CONSTRAINT chk_items_kind CHECK (kind IN ('AVATAR_DECORATION', 'NAMEPLATE', 'PROFILE_EFFECT', 'PROFILE_FRAME',
                                                  'COMMUNITY_ENTRANCE', 'FIRST_MESSAGE_EFFECT', 'GIFT_EFFECT'));

-- +goose Down
ALTER TABLE cosmetics.items
    DROP CONSTRAINT chk_items_kind,
    ADD CONSTRAINT chk_items_kind CHECK (kind IN ('AVATAR_DECORATION', 'NAMEPLATE', 'PROFILE_EFFECT', 'PROFILE_FRAME',
                                                  'COMMUNITY_ENTRANCE', 'FIRST_MESSAGE_EFFECT'));
