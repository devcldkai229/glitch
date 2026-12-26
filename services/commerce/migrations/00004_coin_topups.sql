-- +goose Up
-- Coin top-ups (GL-ADR-043). Coins stay on the Flares ledger (unit
-- FLARE_CREDIT); a top-up is one TOP_UP ledger transaction posted when the
-- order is paid. Local development only: card payments are simulated and
-- PayOS runs against the local mock. A card number or security code is
-- never stored (brand and last four digits only).

ALTER TABLE commerce.ledger_transactions DROP CONSTRAINT chk_ledger_transactions_type,
    ADD CONSTRAINT chk_ledger_transactions_type CHECK (business_type IN ('DAILY_GRANT', 'GIFT_SEND', 'GIFT_REFUND', 'ADJUSTMENT', 'TOP_UP'));

ALTER TABLE commerce.wallet_accounts DROP CONSTRAINT chk_wallet_accounts_purpose,
    ADD CONSTRAINT chk_wallet_accounts_purpose CHECK (purpose IN ('SPENDABLE', 'RECEIVED', 'GRANT_SOURCE', 'GIFT_SINK', 'TOPUP_SOURCE'));

-- Platform account the bought Coins come from (bonus Coins come from GRANT_SOURCE).
INSERT INTO commerce.wallet_accounts (id, owner_type, owner_id, unit_code, purpose)
VALUES ('01a2f000-0000-7000-8000-000000000003', 'PLATFORM', '00000000-0000-0000-0000-000000000000', 'FLARE_CREDIT', 'TOPUP_SOURCE');

-- The first top-up offer (one row): bonus percent and a gift the buyer may send once for free.
CREATE TABLE commerce.topup_offer (
    id                  smallint PRIMARY KEY DEFAULT 1,
    first_bonus_percent integer NOT NULL DEFAULT 20,
    welcome_gift_sku    text,
    updated_at          timestamptz NOT NULL DEFAULT now(),
    version             bigint NOT NULL DEFAULT 1,
    CONSTRAINT chk_topup_offer_single CHECK (id = 1),
    CONSTRAINT chk_topup_offer_percent CHECK (first_bonus_percent BETWEEN 0 AND 100)
);
INSERT INTO commerce.topup_offer (id) VALUES (1);

CREATE TABLE commerce.topup_orders (
    id                     uuid PRIMARY KEY,
    user_id                uuid NOT NULL,
    package_code           text NOT NULL,
    coins                  bigint NOT NULL,
    amount_vnd             bigint NOT NULL,
    method                 text NOT NULL,
    state                  text NOT NULL DEFAULT 'PENDING',
    idempotency_key        text NOT NULL,
    request_hash           bytea NOT NULL,
    card_brand             text,
    card_last4             text,
    provider_order_code    bigint,
    checkout_url           text,
    bonus_coins            bigint NOT NULL DEFAULT 0,
    first_topup            boolean NOT NULL DEFAULT false,
    ledger_transaction_id  uuid REFERENCES commerce.ledger_transactions (id),
    paid_at                timestamptz,
    created_at             timestamptz NOT NULL DEFAULT now(),
    updated_at             timestamptz NOT NULL DEFAULT now(),
    version                bigint NOT NULL DEFAULT 1,
    CONSTRAINT uq_topup_orders_key UNIQUE (user_id, idempotency_key),
    CONSTRAINT uq_topup_orders_provider UNIQUE (provider_order_code),
    CONSTRAINT uq_topup_orders_ledger UNIQUE (ledger_transaction_id),
    CONSTRAINT chk_topup_orders_method CHECK (method IN ('CARD', 'PAYOS')),
    CONSTRAINT chk_topup_orders_state CHECK (state IN ('PENDING', 'PAID', 'CANCELLED', 'EXPIRED')),
    CONSTRAINT chk_topup_orders_amounts CHECK (coins > 0 AND amount_vnd > 0 AND bonus_coins >= 0),
    CONSTRAINT chk_topup_orders_paid CHECK ((state = 'PAID') = (ledger_transaction_id IS NOT NULL AND paid_at IS NOT NULL)),
    CONSTRAINT chk_topup_orders_card CHECK (card_last4 IS NULL OR card_last4 ~ '^[0-9]{4}$'),
    CONSTRAINT chk_topup_orders_key CHECK (char_length(idempotency_key) BETWEEN 8 AND 128)
);
-- "Is this the user's first paid top-up?" and the order history.
CREATE INDEX idx_topup_orders_user ON commerce.topup_orders (user_id, created_at DESC, id DESC);

-- Free sends of one gift (the first top-up's welcome gift).
CREATE TABLE commerce.gift_vouchers (
    id               uuid PRIMARY KEY,
    user_id          uuid NOT NULL,
    gift_sku         text NOT NULL,
    uses_left        integer NOT NULL,
    source_order_id  uuid NOT NULL REFERENCES commerce.topup_orders (id),
    created_at       timestamptz NOT NULL DEFAULT now(),
    updated_at       timestamptz NOT NULL DEFAULT now(),
    version          bigint NOT NULL DEFAULT 1,
    CONSTRAINT uq_gift_vouchers_order UNIQUE (source_order_id),
    CONSTRAINT chk_gift_vouchers_uses CHECK (uses_left >= 0)
);
-- A sender's usable vouchers for one gift.
CREATE INDEX idx_gift_vouchers_user ON commerce.gift_vouchers (user_id, gift_sku) WHERE uses_left > 0;

-- A send paid by a voucher (the platform pays the sink; the sender's wallet is untouched).
ALTER TABLE commerce.gift_sends ADD COLUMN voucher_id uuid REFERENCES commerce.gift_vouchers (id);

-- +goose Down
ALTER TABLE commerce.gift_sends DROP COLUMN IF EXISTS voucher_id;
DROP TABLE IF EXISTS commerce.gift_vouchers;
DROP TABLE IF EXISTS commerce.topup_orders;
DROP TABLE IF EXISTS commerce.topup_offer;
DELETE FROM commerce.wallet_accounts WHERE id = '01a2f000-0000-7000-8000-000000000003';
ALTER TABLE commerce.wallet_accounts DROP CONSTRAINT chk_wallet_accounts_purpose,
    ADD CONSTRAINT chk_wallet_accounts_purpose CHECK (purpose IN ('SPENDABLE', 'RECEIVED', 'GRANT_SOURCE', 'GIFT_SINK'));
ALTER TABLE commerce.ledger_transactions DROP CONSTRAINT chk_ledger_transactions_type,
    ADD CONSTRAINT chk_ledger_transactions_type CHECK (business_type IN ('DAILY_GRANT', 'GIFT_SEND', 'GIFT_REFUND', 'ADJUSTMENT'));
