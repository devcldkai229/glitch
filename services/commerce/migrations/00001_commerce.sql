-- +goose Up
-- Commerce (GL-ADR-042): Flares, a gift simulator on a double-entry ledger.
-- SIMULATED CREDITS ONLY: no purchase, no payout, no withdrawal, no
-- conversion to money. Units are integers (unit_code 'FLARE_CREDIT').
--
-- Invariants:
--   * ledger entries are immutable (trigger refuses UPDATE / DELETE);
--   * each transaction's entries sum to 0 per unit (deferred constraint
--     trigger, checked at COMMIT);
--   * USER spendable balances never go negative (CHECK on the cache, which
--     the posting routine moves in the same transaction as the entries);
--   * one transaction per business operation and per (actor, idempotency key).

CREATE TABLE commerce.gift_definitions (
    id                 uuid PRIMARY KEY,
    sku                text NOT NULL,
    name               text NOT NULL,
    price_units        bigint NOT NULL,
    price_revision     integer NOT NULL DEFAULT 1,
    -- Visual: a Cosmetics / PVFX asset key and an animation profile; the
    -- overlay renderer whitelists both (no URL or script from the catalog).
    asset_key          text NOT NULL,
    animation_profile  text NOT NULL,
    tier               text NOT NULL,
    sort_order         integer NOT NULL DEFAULT 0,
    state              text NOT NULL,
    created_at         timestamptz NOT NULL DEFAULT now(),
    updated_at         timestamptz NOT NULL DEFAULT now(),
    version            bigint NOT NULL DEFAULT 1,
    CONSTRAINT uq_gift_definitions_sku UNIQUE (sku),
    CONSTRAINT chk_gift_definitions_price CHECK (price_units > 0 AND price_units <= 100000),
    CONSTRAINT chk_gift_definitions_tier CHECK (tier IN ('SMALL', 'MEDIUM', 'LARGE', 'EPIC')),
    CONSTRAINT chk_gift_definitions_state CHECK (state IN ('ACTIVE', 'RETIRED')),
    CONSTRAINT chk_gift_definitions_sku CHECK (sku ~ '^[a-z0-9][a-z0-9_.-]{1,63}$')
);

-- owner_type USER: a person's simulated wallet. PLATFORM: system accounts
-- (the grant source and the gift sink); they may go negative.
CREATE TABLE commerce.wallet_accounts (
    id             uuid PRIMARY KEY,
    owner_type     text NOT NULL,
    owner_id       uuid NOT NULL,
    unit_code      text NOT NULL,
    purpose        text NOT NULL DEFAULT 'SPENDABLE',
    balance_cache  bigint NOT NULL DEFAULT 0,
    state          text NOT NULL DEFAULT 'ACTIVE',
    created_at     timestamptz NOT NULL DEFAULT now(),
    updated_at     timestamptz NOT NULL DEFAULT now(),
    version        bigint NOT NULL DEFAULT 1,
    CONSTRAINT uq_wallet_accounts_owner UNIQUE (owner_type, owner_id, unit_code, purpose),
    CONSTRAINT chk_wallet_accounts_owner_type CHECK (owner_type IN ('USER', 'PLATFORM')),
    CONSTRAINT chk_wallet_accounts_unit CHECK (unit_code IN ('FLARE_CREDIT')),
    CONSTRAINT chk_wallet_accounts_purpose CHECK (purpose IN ('SPENDABLE', 'RECEIVED', 'GRANT_SOURCE', 'GIFT_SINK')),
    CONSTRAINT chk_wallet_accounts_state CHECK (state IN ('ACTIVE', 'FROZEN')),
    CONSTRAINT chk_wallet_accounts_nonneg CHECK (owner_type = 'PLATFORM' OR balance_cache >= 0)
);

CREATE TABLE commerce.ledger_transactions (
    id               uuid PRIMARY KEY,
    business_type    text NOT NULL,
    business_id      uuid NOT NULL,
    actor_id         uuid NOT NULL,
    idempotency_key  text NOT NULL,
    request_hash     bytea NOT NULL,
    state            text NOT NULL DEFAULT 'COMMITTED',
    reversal_of      uuid REFERENCES commerce.ledger_transactions (id),
    created_at       timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT uq_ledger_transactions_business UNIQUE (business_type, business_id),
    CONSTRAINT uq_ledger_transactions_idempotency UNIQUE (actor_id, idempotency_key),
    CONSTRAINT chk_ledger_transactions_type CHECK (business_type IN ('DAILY_GRANT', 'GIFT_SEND', 'GIFT_REFUND', 'ADJUSTMENT')),
    CONSTRAINT chk_ledger_transactions_state CHECK (state IN ('COMMITTED')),
    CONSTRAINT chk_ledger_transactions_key CHECK (char_length(idempotency_key) BETWEEN 8 AND 128)
);
-- A reversal can exist at most once per original.
CREATE UNIQUE INDEX uq_ledger_transactions_reversal ON commerce.ledger_transactions (reversal_of)
    WHERE reversal_of IS NOT NULL;
-- Spending history of one actor, newest first.
CREATE INDEX idx_ledger_transactions_actor ON commerce.ledger_transactions (actor_id, created_at DESC, id DESC);

CREATE TABLE commerce.ledger_entries (
    id              uuid PRIMARY KEY,
    transaction_id  uuid NOT NULL REFERENCES commerce.ledger_transactions (id),
    account_id      uuid NOT NULL REFERENCES commerce.wallet_accounts (id),
    unit_code       text NOT NULL,
    delta_units     bigint NOT NULL,
    created_at      timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT chk_ledger_entries_delta CHECK (delta_units <> 0)
);
-- Account statement / reconciliation (sum per account).
CREATE INDEX idx_ledger_entries_account ON commerce.ledger_entries (account_id, created_at, id);
CREATE INDEX idx_ledger_entries_transaction ON commerce.ledger_entries (transaction_id);

-- +goose StatementBegin
CREATE FUNCTION commerce.ledger_entries_immutable() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'ledger entries are immutable; post a compensating transaction'
        USING ERRCODE = 'restrict_violation';
END;
$$;
-- +goose StatementEnd
CREATE TRIGGER trg_ledger_entries_immutable
    BEFORE UPDATE OR DELETE ON commerce.ledger_entries
    FOR EACH ROW EXECUTE FUNCTION commerce.ledger_entries_immutable();

-- +goose StatementBegin
CREATE FUNCTION commerce.ledger_entries_balanced() RETURNS trigger
LANGUAGE plpgsql AS $$
DECLARE
    bad text;
BEGIN
    SELECT unit_code INTO bad FROM commerce.ledger_entries
     WHERE transaction_id = NEW.transaction_id
     GROUP BY unit_code HAVING sum(delta_units) <> 0
     LIMIT 1;
    IF bad IS NOT NULL THEN
        RAISE EXCEPTION 'ledger transaction % is unbalanced in %', NEW.transaction_id, bad
            USING ERRCODE = 'check_violation';
    END IF;
    RETURN NULL;
END;
$$;
-- +goose StatementEnd
CREATE CONSTRAINT TRIGGER trg_ledger_entries_balanced
    AFTER INSERT ON commerce.ledger_entries
    DEFERRABLE INITIALLY DEFERRED
    FOR EACH ROW EXECUTE FUNCTION commerce.ledger_entries_balanced();

CREATE TABLE commerce.gift_sends (
    id                     uuid PRIMARY KEY,
    sender_id              uuid NOT NULL,
    recipient_id           uuid NOT NULL,
    broadcast_id           uuid NOT NULL,
    generation             integer NOT NULL,
    gift_id                uuid NOT NULL REFERENCES commerce.gift_definitions (id),
    price_revision         integer NOT NULL,
    quantity               integer NOT NULL,
    unit_price             bigint NOT NULL,
    total_units            bigint NOT NULL,
    ledger_transaction_id  uuid NOT NULL REFERENCES commerce.ledger_transactions (id),
    state                  text NOT NULL DEFAULT 'COMMITTED',
    refund_transaction_id  uuid REFERENCES commerce.ledger_transactions (id),
    created_at             timestamptz NOT NULL DEFAULT now(),
    updated_at             timestamptz NOT NULL DEFAULT now(),
    version                bigint NOT NULL DEFAULT 1,
    CONSTRAINT uq_gift_sends_ledger UNIQUE (ledger_transaction_id),
    CONSTRAINT chk_gift_sends_self CHECK (sender_id <> recipient_id),
    CONSTRAINT chk_gift_sends_quantity CHECK (quantity BETWEEN 1 AND 99),
    CONSTRAINT chk_gift_sends_total CHECK (total_units = unit_price * quantity AND total_units > 0),
    CONSTRAINT chk_gift_sends_state CHECK (state IN ('COMMITTED', 'REFUNDED')),
    CONSTRAINT chk_gift_sends_refund CHECK ((state = 'REFUNDED') = (refund_transaction_id IS NOT NULL))
);
-- Receipts / spending history of a sender; gifts in one broadcast (overlay replay, host totals).
CREATE INDEX idx_gift_sends_sender ON commerce.gift_sends (sender_id, created_at DESC, id DESC);
CREATE INDEX idx_gift_sends_broadcast ON commerce.gift_sends (broadcast_id, created_at DESC, id DESC);

-- Per-broadcast gift policy (host can switch gifts off independently of Live).
CREATE TABLE commerce.broadcast_gift_policies (
    broadcast_id  uuid PRIMARY KEY,
    host_user_id  uuid NOT NULL,
    enabled       boolean NOT NULL DEFAULT true,
    updated_at    timestamptz NOT NULL DEFAULT now(),
    version       bigint NOT NULL DEFAULT 1
);

CREATE TABLE commerce.outbox_events (
    event_id          uuid PRIMARY KEY,
    aggregate_type    text NOT NULL,
    aggregate_id      uuid NOT NULL,
    aggregate_version bigint,
    event_type        text NOT NULL,
    schema_version    integer NOT NULL DEFAULT 1,
    occurred_at       timestamptz NOT NULL,
    created_at        timestamptz NOT NULL DEFAULT now(),
    payload           jsonb,
    published_at      timestamptz,
    attempts          integer NOT NULL DEFAULT 0,
    next_attempt_at   timestamptz,
    lease_owner       text,
    lease_until       timestamptz,
    failure_code      text
);
CREATE INDEX idx_commerce_outbox_due ON commerce.outbox_events (next_attempt_at, created_at)
    WHERE published_at IS NULL;

-- Platform accounts (fixed ids): the simulated grant source and the gift sink.
INSERT INTO commerce.wallet_accounts (id, owner_type, owner_id, unit_code, purpose)
VALUES ('01a2f000-0000-7000-8000-000000000001', 'PLATFORM', '00000000-0000-0000-0000-000000000000', 'FLARE_CREDIT', 'GRANT_SOURCE'),
       ('01a2f000-0000-7000-8000-000000000002', 'PLATFORM', '00000000-0000-0000-0000-000000000000', 'FLARE_CREDIT', 'GIFT_SINK');

-- +goose Down
DROP TABLE IF EXISTS commerce.outbox_events;
DROP TABLE IF EXISTS commerce.broadcast_gift_policies;
DROP TABLE IF EXISTS commerce.gift_sends;
DROP TABLE IF EXISTS commerce.ledger_entries;
DROP FUNCTION IF EXISTS commerce.ledger_entries_balanced();
DROP FUNCTION IF EXISTS commerce.ledger_entries_immutable();
DROP TABLE IF EXISTS commerce.ledger_transactions;
DROP TABLE IF EXISTS commerce.wallet_accounts;
DROP TABLE IF EXISTS commerce.gift_definitions;
