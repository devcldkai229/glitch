-- +goose Up
-- Payments (GL-ADR-028): PayOS payment links and a simulated card vault.
-- Prices move to VND (PayOS settles VND only; VND has no minor unit, so
-- price_minor is whole đồng). Existing invoices keep their own currency.
UPDATE subscription.plans SET currency = 'VND', updated_at = now(), version = version + 1
 WHERE code IN ('FREE', 'COMMUNITY_FREE');
UPDATE subscription.plans SET price_minor = 99000, currency = 'VND', updated_at = now(), version = version + 1
 WHERE code = 'PLUS';
UPDATE subscription.plans SET price_minor = 399000, currency = 'VND', updated_at = now(), version = version + 1
 WHERE code = 'COMMUNITY_PRO';

-- Saved cards. NEVER the full card number or the CVC: only what a receipt
-- shows (brand, last4, expiry, holder) and a keyed HMAC fingerprint so the
-- same card is not saved twice. The simulator decides the charge outcome
-- from test-card rules at save time (charge_behavior).
CREATE TABLE subscription.payment_methods (
    id               uuid PRIMARY KEY,
    subscriber_type  text NOT NULL,
    subscriber_id    uuid NOT NULL,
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
    CONSTRAINT chk_payment_methods_subscriber_type CHECK (subscriber_type IN ('USER', 'COMMUNITY')),
    CONSTRAINT chk_payment_methods_kind CHECK (kind IN ('CARD')),
    CONSTRAINT chk_payment_methods_brand CHECK (brand IN ('VISA', 'MASTERCARD', 'AMEX', 'JCB', 'NAPAS', 'UNKNOWN')),
    CONSTRAINT chk_payment_methods_last4 CHECK (last4 ~ '^[0-9]{4}$'),
    CONSTRAINT chk_payment_methods_exp CHECK (exp_month BETWEEN 1 AND 12 AND exp_year BETWEEN 2000 AND 2100),
    CONSTRAINT chk_payment_methods_fingerprint CHECK (octet_length(fingerprint) = 32),
    CONSTRAINT chk_payment_methods_behavior CHECK (charge_behavior IN ('APPROVE', 'DECLINE', 'INSUFFICIENT_FUNDS')),
    CONSTRAINT chk_payment_methods_status CHECK (status IN ('ACTIVE', 'REMOVED'))
);

-- List a subscriber's cards (and pick the default) by subscriber.
CREATE INDEX idx_payment_methods_subscriber
    ON subscription.payment_methods (subscriber_type, subscriber_id, created_at DESC)
    WHERE status = 'ACTIVE';
-- One active entry per physical card per subscriber.
CREATE UNIQUE INDEX uq_payment_methods_fingerprint
    ON subscription.payment_methods (subscriber_type, subscriber_id, fingerprint)
    WHERE status = 'ACTIVE';
-- At most one default.
CREATE UNIQUE INDEX uq_payment_methods_default
    ON subscription.payment_methods (subscriber_type, subscriber_id)
    WHERE status = 'ACTIVE' AND is_default;

-- PayOS order codes are positive integers (≤ 2^53).
CREATE SEQUENCE subscription.payment_order_code_seq START 100001;

-- One row per attempt to pay an invoice. A settled attempt drives the
-- existing PaymentEvent path with event_key = attempt id (processed once).
CREATE TABLE subscription.payment_attempts (
    id                uuid PRIMARY KEY,
    invoice_id        uuid NOT NULL REFERENCES subscription.invoices (id),
    provider          text NOT NULL,
    order_code        bigint NOT NULL DEFAULT nextval('subscription.payment_order_code_seq'),
    payment_method_id uuid REFERENCES subscription.payment_methods (id),
    amount_minor      bigint NOT NULL,
    currency          char(3) NOT NULL,
    status            text NOT NULL DEFAULT 'PENDING',
    provider_ref      text,
    checkout_url      text,
    qr_code           text,
    failure_code      text,
    idempotency_key   uuid NOT NULL,
    actor_user_id     uuid,
    expires_at        timestamptz,
    settled_at        timestamptz,
    created_at        timestamptz NOT NULL DEFAULT now(),
    updated_at        timestamptz NOT NULL DEFAULT now(),
    version           bigint NOT NULL DEFAULT 1,
    CONSTRAINT uq_payment_attempts_order_code UNIQUE (order_code),
    CONSTRAINT uq_payment_attempts_idempotency UNIQUE (invoice_id, idempotency_key),
    CONSTRAINT chk_payment_attempts_provider CHECK (provider IN ('PAYOS', 'CARD')),
    CONSTRAINT chk_payment_attempts_status CHECK (status IN ('PENDING', 'SUCCEEDED', 'FAILED', 'EXPIRED', 'CANCELLED')),
    CONSTRAINT chk_payment_attempts_amount CHECK (amount_minor > 0)
);

-- Open attempts of an invoice (reuse a pending PayOS link, auto-charge guard).
CREATE INDEX idx_payment_attempts_invoice
    ON subscription.payment_attempts (invoice_id, created_at DESC);

-- +goose Down
DROP TABLE IF EXISTS subscription.payment_attempts;
DROP SEQUENCE IF EXISTS subscription.payment_order_code_seq;
DROP TABLE IF EXISTS subscription.payment_methods;
UPDATE subscription.plans SET price_minor = 499, currency = 'USD' WHERE code = 'PLUS';
UPDATE subscription.plans SET price_minor = 1999, currency = 'USD' WHERE code = 'COMMUNITY_PRO';
UPDATE subscription.plans SET currency = 'USD' WHERE code IN ('FREE', 'COMMUNITY_FREE');
