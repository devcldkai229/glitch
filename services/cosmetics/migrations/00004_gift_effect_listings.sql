-- +goose Up
-- Designer-made Live gift effects (GL-ADR-042 extension, owner request
-- 2026-11-30): a designer authors a GIFT_EFFECT item and lists it for a price
-- in simulated Flares credits. The listing is the offer; Commerce pins
-- (item, revision) and the price into its gift catalog on its next sync and
-- remains the ledger authority. The listing follows the item's status:
-- only PUBLISHED effects are offered.
CREATE TABLE cosmetics.gift_effect_listings (
    item_id       uuid PRIMARY KEY REFERENCES cosmetics.items (id),
    price_credits integer NOT NULL,
    tier          text NOT NULL,
    updated_by    uuid NOT NULL,
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now(),
    version       bigint NOT NULL DEFAULT 1,
    -- Same bounds as commerce.gift_definitions (price_units 1..100000, tiers).
    CONSTRAINT chk_gift_effect_listings_price CHECK (price_credits BETWEEN 1 AND 100000),
    CONSTRAINT chk_gift_effect_listings_tier CHECK (tier IN ('SMALL', 'MEDIUM', 'LARGE', 'EPIC'))
);

-- +goose Down
DROP TABLE IF EXISTS cosmetics.gift_effect_listings;
