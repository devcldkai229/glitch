-- Cosmetic packs bought with Coins (GL-ADR-057). Cosmetics owns the pack and
-- its list price; Commerce owns the order and the money. A purchase is the
-- saga packbuy.v1 (state in commerce.saga_instances): debit the buyer's Coins
-- into the platform sales account, ask Cosmetics to grant the items, then
-- complete; when the grant cannot happen the debit is refunded with a
-- reversing transaction (the ledger stays append-only).

-- +goose Up
ALTER TABLE commerce.ledger_transactions DROP CONSTRAINT chk_ledger_transactions_type,
    ADD CONSTRAINT chk_ledger_transactions_type CHECK (business_type IN
        ('DAILY_GRANT', 'GIFT_SEND', 'GIFT_REFUND', 'ADJUSTMENT', 'TOP_UP', 'LEADERBOARD_REWARD', 'PACK_PURCHASE', 'PACK_REFUND'));

ALTER TABLE commerce.wallet_accounts DROP CONSTRAINT chk_wallet_accounts_purpose,
    ADD CONSTRAINT chk_wallet_accounts_purpose CHECK (purpose IN
        ('SPENDABLE', 'RECEIVED', 'GRANT_SOURCE', 'GIFT_SINK', 'TOPUP_SOURCE', 'SALES_SINK'));

-- Coins spent on packs land here (platform account, may not go negative in
-- practice; refunds move them back).
INSERT INTO commerce.wallet_accounts (id, owner_type, owner_id, unit_code, purpose)
VALUES ('01a2f000-0000-7000-8000-000000000004', 'PLATFORM', '00000000-0000-0000-0000-000000000000', 'FLARE_CREDIT', 'SALES_SINK')
ON CONFLICT DO NOTHING;

CREATE TABLE commerce.pack_orders (
    id                    uuid        PRIMARY KEY,
    user_id               uuid        NOT NULL,
    pack_slug             text        NOT NULL,
    -- The price when the order was made (Cosmetics may change it later).
    price_coins           bigint      NOT NULL,
    state                 text        NOT NULL DEFAULT 'PENDING',
    failure_code          text,
    idempotency_key       text        NOT NULL,
    debit_transaction_id  uuid,
    refund_transaction_id uuid,
    completed_at          timestamptz,
    created_at            timestamptz NOT NULL DEFAULT now(),
    updated_at            timestamptz NOT NULL DEFAULT now(),
    version               bigint      NOT NULL DEFAULT 1,
    CONSTRAINT uq_pack_orders_user_key UNIQUE (user_id, idempotency_key),
    CONSTRAINT chk_pack_orders_price CHECK (price_coins > 0),
    CONSTRAINT chk_pack_orders_state CHECK (state IN ('PENDING', 'PAID', 'COMPLETED', 'REFUNDED', 'FAILED')),
    CONSTRAINT chk_pack_orders_key CHECK (char_length(idempotency_key) BETWEEN 8 AND 128),
    CONSTRAINT chk_pack_orders_slug CHECK (char_length(pack_slug) BETWEEN 1 AND 128),
    CONSTRAINT chk_pack_orders_paid CHECK ((state IN ('PAID', 'COMPLETED', 'REFUNDED')) = (debit_transaction_id IS NOT NULL)),
    CONSTRAINT chk_pack_orders_refund CHECK ((state = 'REFUNDED') = (refund_transaction_id IS NOT NULL)),
    CONSTRAINT fk_pack_orders_debit FOREIGN KEY (debit_transaction_id) REFERENCES commerce.ledger_transactions (id),
    CONSTRAINT fk_pack_orders_refund FOREIGN KEY (refund_transaction_id) REFERENCES commerce.ledger_transactions (id)
);

-- The buyer's orders, newest first (GET /v1/pack-orders): user_id, created_at.
CREATE INDEX idx_pack_orders_user_created ON commerce.pack_orders (user_id, created_at DESC, id DESC);

-- +goose Down
DROP TABLE commerce.pack_orders;
DELETE FROM commerce.wallet_accounts WHERE id = '01a2f000-0000-7000-8000-000000000004';
ALTER TABLE commerce.wallet_accounts DROP CONSTRAINT chk_wallet_accounts_purpose,
    ADD CONSTRAINT chk_wallet_accounts_purpose CHECK (purpose IN
        ('SPENDABLE', 'RECEIVED', 'GRANT_SOURCE', 'GIFT_SINK', 'TOPUP_SOURCE'));
ALTER TABLE commerce.ledger_transactions DROP CONSTRAINT chk_ledger_transactions_type,
    ADD CONSTRAINT chk_ledger_transactions_type CHECK (business_type IN
        ('DAILY_GRANT', 'GIFT_SEND', 'GIFT_REFUND', 'ADJUSTMENT', 'TOP_UP', 'LEADERBOARD_REWARD'));
