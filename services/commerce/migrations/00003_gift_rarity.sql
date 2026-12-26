-- +goose Up
-- A gift's rarity comes from its Cosmetics effect (synced every minute).
-- LEGENDARY gifts are announced platform-wide on every live (owner request
-- 2026-11-30): the relay publishes a "legendary" frame to rt:live:global.
ALTER TABLE commerce.gift_definitions ADD COLUMN rarity text NOT NULL DEFAULT 'COMMON';
ALTER TABLE commerce.gift_definitions ADD CONSTRAINT chk_gift_definitions_rarity
    CHECK (rarity IN ('COMMON', 'RARE', 'EPIC', 'LEGENDARY'));

-- +goose Down
ALTER TABLE commerce.gift_definitions DROP CONSTRAINT IF EXISTS chk_gift_definitions_rarity;
ALTER TABLE commerce.gift_definitions DROP COLUMN IF EXISTS rarity;
