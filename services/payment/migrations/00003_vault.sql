-- Card vault in the Payment Service (GL-ADR-059; moved from Subscription,
-- GL-ADR-028). NEVER the full card number or the CVC: only what a receipt
-- shows (brand, last4, expiry, holder) and a keyed HMAC fingerprint so the
-- same card is not saved twice. The simulated network decides the charge
-- outcome from test-card rules at save time (charge_behavior). Holders are
-- the subscriber accounts of the owners (a user or a community); who may
-- manage a holder's cards is decided by the owner service, not here.

-- +goose Up
SET LOCAL lock_timeout = '5s';

CREATE TABLE payment.payment_methods (
    id               uuid PRIMARY KEY,
    holder_type      text NOT NULL,
    holder_id        uuid NOT NULL,
    kind             text NOT NULL DEFAULT 'CARD',
    brand            text NOT NULL,
    last4            char(4) NOT NULL,
    exp_month        smallint NOT NULL,
    exp_year         smallint NOT NULL,
    holder_name      varchar(100) NOT NULL,
    fingerprint      bytea NOT NULL,
    charge_behavior  text NOT NULL DEFAULT 'APPROVE',
    is_default       boolean NOT NULL DEFAULT false,
    status           text NOT NULL DEFAULT 'ACTIVE',
    created_at       timestamptz NOT NULL DEFAULT now(),
    updated_at       timestamptz NOT NULL DEFAULT now(),
    version          bigint NOT NULL DEFAULT 1,
    CONSTRAINT chk_payment_methods_holder_type CHECK (holder_type IN ('USER', 'COMMUNITY')),
    CONSTRAINT chk_payment_methods_kind CHECK (kind IN ('CARD')),
    CONSTRAINT chk_payment_methods_brand CHECK (brand IN ('VISA', 'MASTERCARD', 'AMEX', 'JCB', 'NAPAS', 'UNKNOWN')),
    CONSTRAINT chk_payment_methods_last4 CHECK (last4 ~ '^[0-9]{4}$'),
    CONSTRAINT chk_payment_methods_exp CHECK (exp_month BETWEEN 1 AND 12 AND exp_year BETWEEN 2000 AND 2100),
    CONSTRAINT chk_payment_methods_fingerprint CHECK (octet_length(fingerprint) = 32),
    CONSTRAINT chk_payment_methods_behavior CHECK (charge_behavior IN ('APPROVE', 'DECLINE', 'INSUFFICIENT_FUNDS')),
    CONSTRAINT chk_payment_methods_status CHECK (status IN ('ACTIVE', 'REMOVED'))
);
-- Query: a holder's cards, newest first (WHERE holder_type = $1 AND holder_id = $2 AND status = 'ACTIVE' ORDER BY created_at DESC).
CREATE INDEX idx_payment_methods_holder ON payment.payment_methods (holder_type, holder_id, created_at DESC) WHERE status = 'ACTIVE';
-- One active entry per physical card per holder (an idempotent re-add returns it).
CREATE UNIQUE INDEX uq_payment_methods_fingerprint ON payment.payment_methods (holder_type, holder_id, fingerprint) WHERE status = 'ACTIVE';
-- At most one default per holder.
CREATE UNIQUE INDEX uq_payment_methods_default ON payment.payment_methods (holder_type, holder_id) WHERE status = 'ACTIVE' AND is_default;

-- A card intent may charge a saved card.
ALTER TABLE payment.payment_intents ADD COLUMN payment_method_id uuid REFERENCES payment.payment_methods (id);

-- +goose Down
ALTER TABLE payment.payment_intents DROP COLUMN IF EXISTS payment_method_id;
DROP TABLE IF EXISTS payment.payment_methods;
