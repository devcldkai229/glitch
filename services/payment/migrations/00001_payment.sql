-- Payment Service (GL-ADR-053): payment intents and their outbox. An owner
-- service (Commerce today, Subscription next) asks for one intent per
-- business record; the provider result reaches the owner as an event.

-- +goose Up
CREATE TABLE payment.payment_intents (
    id            uuid PRIMARY KEY,
    owner         text NOT NULL,
    owner_ref     text NOT NULL,
    payer_id      uuid NOT NULL,
    amount_minor  bigint NOT NULL,
    currency      text NOT NULL DEFAULT 'VND',
    method        text NOT NULL,
    description   text NOT NULL DEFAULT '',
    state         text NOT NULL,
    provider_ref  bigint,
    checkout_url  text,
    card_brand    text,
    card_last4    text,
    failure_code  text,
    expires_at    timestamptz,
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now(),
    version       bigint NOT NULL DEFAULT 1,
    -- Query: idempotent create and the owner's lookup (WHERE owner = $1 AND owner_ref = $2).
    CONSTRAINT uq_payment_intents_owner_ref UNIQUE (owner, owner_ref),
    CONSTRAINT uq_payment_intents_provider_ref UNIQUE (provider_ref),
    CONSTRAINT chk_payment_intents_owner CHECK (owner IN ('commerce', 'subscription')),
    CONSTRAINT chk_payment_intents_method CHECK (method IN ('CARD', 'PAYOS')),
    CONSTRAINT chk_payment_intents_state CHECK (state IN ('PENDING', 'SUCCEEDED', 'FAILED', 'CANCELLED', 'EXPIRED', 'REFUNDED')),
    CONSTRAINT chk_payment_intents_amount CHECK (amount_minor BETWEEN 1000 AND 100000000),
    CONSTRAINT chk_payment_intents_currency CHECK (currency = 'VND'),
    CONSTRAINT chk_payment_intents_last4 CHECK (card_last4 IS NULL OR card_last4 ~ '^[0-9]{4}$')
);
-- Query: expiry sweep — PENDING intents past expires_at (WHERE state = 'PENDING' AND expires_at < now).
CREATE INDEX idx_payment_intents_pending_expiry ON payment.payment_intents (expires_at) WHERE state = 'PENDING';

CREATE TABLE payment.outbox_events (
    event_id        uuid PRIMARY KEY,
    aggregate_id    uuid NOT NULL,
    event_type      text NOT NULL,
    owner           text NOT NULL,
    occurred_at     timestamptz NOT NULL,
    payload         jsonb NOT NULL,
    trace_parent    text,
    created_at      timestamptz NOT NULL DEFAULT now(),
    published_at    timestamptz,
    attempts        integer NOT NULL DEFAULT 0,
    next_attempt_at timestamptz NOT NULL DEFAULT now(),
    failure_code    text
);
-- Query: due undelivered events (WHERE published_at IS NULL AND next_attempt_at <= now ORDER BY next_attempt_at).
CREATE INDEX idx_payment_outbox_due ON payment.outbox_events (next_attempt_at) WHERE published_at IS NULL;

-- +goose Down
DROP TABLE IF EXISTS payment.outbox_events;
DROP TABLE IF EXISTS payment.payment_intents;
