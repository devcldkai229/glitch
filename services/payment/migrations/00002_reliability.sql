-- Payment reliability (GL-ADR-058): what the provider was asked and said,
-- every state change with its source, refunds as their own records, the
-- webhook inbox, and the reconciliation schedule that replaces the expiry
-- sweep. Metadata changes and small new tables only; the backfill touches
-- PENDING / unconfirmed rows of a local table.

-- +goose Up
SET LOCAL lock_timeout = '5s';

ALTER TABLE payment.payment_intents
    -- What the money is for (notifications, reports); owners send it.
    ADD COLUMN purpose text NOT NULL DEFAULT 'OTHER',
    -- PayOS link: NONE (card / not asked yet), CREATED, UNKNOWN (the create
    -- call timed out: the reconciler asks PayOS whether it exists).
    ADD COLUMN link_state text NOT NULL DEFAULT 'NONE',
    -- Reconciliation schedule: set while the provider still has to confirm
    -- the intent's state (PENDING, or closed locally while PayOS was
    -- unreachable); NULL once the provider agrees.
    ADD COLUMN next_reconcile_at timestamptz,
    ADD COLUMN reconcile_attempts integer NOT NULL DEFAULT 0,
    -- A payment the provider confirmed after the intent was closed locally
    -- (CANCELLED / EXPIRED → SUCCEEDED): the owner refunds it.
    ADD COLUMN late_success boolean NOT NULL DEFAULT false,
    ADD CONSTRAINT chk_payment_intents_purpose CHECK (purpose IN ('TOPUP', 'SUBSCRIPTION', 'OTHER')),
    ADD CONSTRAINT chk_payment_intents_link_state CHECK (link_state IN ('NONE', 'CREATED', 'UNKNOWN'));

UPDATE payment.payment_intents SET link_state = 'CREATED' WHERE provider_ref IS NOT NULL;
UPDATE payment.payment_intents SET next_reconcile_at = COALESCE(expires_at, now())
    WHERE state = 'PENDING' AND method = 'PAYOS';

-- Query: the reconciler — WHERE next_reconcile_at <= now ORDER BY next_reconcile_at LIMIT n.
-- Replaces idx_payment_intents_pending_expiry (the expiry sweep it served is gone).
CREATE INDEX idx_payment_intents_reconcile ON payment.payment_intents (next_reconcile_at) WHERE next_reconcile_at IS NOT NULL;
DROP INDEX IF EXISTS payment.idx_payment_intents_pending_expiry;
-- Query: gauge payment_late_success_unrefunded — late successes nobody refunded
-- (WHERE late_success AND state = 'SUCCEEDED' AND updated_at < now - 1 h). Rare rows.
CREATE INDEX idx_payment_intents_late ON payment.payment_intents (updated_at) WHERE late_success AND state = 'SUCCEEDED';

-- Every state change, with who caused it (append-only: disputes, audit).
CREATE TABLE payment.intent_transitions (
    id           bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    intent_id    uuid NOT NULL REFERENCES payment.payment_intents (id),
    from_state   text,
    to_state     text NOT NULL,
    source       text NOT NULL,
    reason       text,
    trace_parent text,
    created_at   timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT chk_intent_transitions_source CHECK (source IN ('api', 'owner', 'webhook', 'reconcile', 'operator', 'refund'))
);
-- Query: an intent's history (WHERE intent_id = $1 ORDER BY id).
CREATE INDEX idx_intent_transitions_intent ON payment.intent_transitions (intent_id, id);

-- Refunds (full amount for now; amount_minor keeps partial refunds possible).
CREATE TABLE payment.refunds (
    id              uuid PRIMARY KEY,
    intent_id       uuid NOT NULL REFERENCES payment.payment_intents (id),
    amount_minor    bigint NOT NULL,
    reason          text NOT NULL,
    requested_by    text NOT NULL,
    idempotency_key text NOT NULL,
    state           text NOT NULL DEFAULT 'PENDING',
    attempts        integer NOT NULL DEFAULT 0,
    next_attempt_at timestamptz NOT NULL DEFAULT now(),
    provider_ref    text,
    failure_code    text,
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now(),
    version         bigint NOT NULL DEFAULT 1,
    -- Query: the idempotent request (WHERE intent_id = $1 AND idempotency_key = $2).
    CONSTRAINT uq_refunds_key UNIQUE (intent_id, idempotency_key),
    CONSTRAINT chk_refunds_amount CHECK (amount_minor > 0),
    CONSTRAINT chk_refunds_state CHECK (state IN ('PENDING', 'SUCCEEDED', 'FAILED')),
    CONSTRAINT chk_refunds_reason CHECK (reason IN ('SAGA_COMPENSATION', 'LATE_PAYMENT', 'DUPLICATE_PAYMENT', 'OPERATOR'))
);
-- One live refund per intent (full refunds): a second request with another
-- key gets the live one back; a FAILED refund may be followed by a new one.
CREATE UNIQUE INDEX uq_refunds_live ON payment.refunds (intent_id) WHERE state IN ('PENDING', 'SUCCEEDED');
-- Query: refund worker — WHERE state = 'PENDING' AND next_attempt_at <= now ORDER BY next_attempt_at.
CREATE INDEX idx_refunds_due ON payment.refunds (next_attempt_at) WHERE state = 'PENDING';
-- Query: gauge payment_refunds_failed and the operator list (WHERE state = 'FAILED').
CREATE INDEX idx_refunds_failed ON payment.refunds (updated_at) WHERE state = 'FAILED';

-- Every call to a provider: evidence for disputes and the error-rate alert.
-- Sanitised: no card number, no signature, no key; detail is a short code.
CREATE TABLE payment.provider_calls (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    provider    text NOT NULL,
    op          text NOT NULL,
    order_code  bigint,
    http_status integer,
    latency_ms  integer NOT NULL,
    outcome     text NOT NULL,
    detail      text,
    created_at  timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT chk_provider_calls_outcome CHECK (outcome IN ('OK', 'REJECTED', 'ERROR', 'TIMEOUT'))
);
-- Query: one order's calls (WHERE order_code = $1 ORDER BY id).
CREATE INDEX idx_provider_calls_order ON payment.provider_calls (order_code, id) WHERE order_code IS NOT NULL;

-- Webhook inbox: a verified notification is stored and acknowledged at
-- once; the worker applies it later (at least once, deduplicated here).
CREATE TABLE payment.provider_events (
    id                uuid PRIMARY KEY,
    provider          text NOT NULL,
    provider_event_id text NOT NULL,
    order_code        bigint NOT NULL,
    paid              boolean NOT NULL,
    amount_minor      bigint NOT NULL,
    payload           jsonb NOT NULL,
    received_at       timestamptz NOT NULL DEFAULT now(),
    attempts          integer NOT NULL DEFAULT 0,
    next_attempt_at   timestamptz NOT NULL DEFAULT now(),
    processed_at      timestamptz,
    outcome           text,
    -- Query: dedup on insert (ON CONFLICT (provider, provider_event_id)).
    CONSTRAINT uq_provider_events UNIQUE (provider, provider_event_id),
    CONSTRAINT chk_provider_events_outcome CHECK (outcome IS NULL OR outcome IN ('APPLIED', 'DUPLICATE', 'UNKNOWN_ORDER', 'AMOUNT_MISMATCH', 'NOT_PAID'))
);
-- Query: inbox worker — WHERE processed_at IS NULL AND next_attempt_at <= now ORDER BY next_attempt_at.
CREATE INDEX idx_provider_events_due ON payment.provider_events (next_attempt_at) WHERE processed_at IS NULL;

-- Two delivery channels per event: the owner's callback and the event bus
-- (Notification); each fails and retries on its own.
ALTER TABLE payment.outbox_events
    ADD COLUMN channel text NOT NULL DEFAULT 'callback',
    ADD CONSTRAINT chk_outbox_events_channel CHECK (channel IN ('callback', 'bus'));

-- +goose Down
ALTER TABLE payment.outbox_events DROP CONSTRAINT IF EXISTS chk_outbox_events_channel, DROP COLUMN IF EXISTS channel;
DROP TABLE IF EXISTS payment.provider_events;
DROP TABLE IF EXISTS payment.provider_calls;
DROP TABLE IF EXISTS payment.refunds;
DROP TABLE IF EXISTS payment.intent_transitions;
DROP INDEX IF EXISTS payment.idx_payment_intents_reconcile;
CREATE INDEX IF NOT EXISTS idx_payment_intents_pending_expiry ON payment.payment_intents (expires_at) WHERE state = 'PENDING';
ALTER TABLE payment.payment_intents
    DROP CONSTRAINT IF EXISTS chk_payment_intents_link_state,
    DROP CONSTRAINT IF EXISTS chk_payment_intents_purpose,
    DROP COLUMN IF EXISTS late_success,
    DROP COLUMN IF EXISTS reconcile_attempts,
    DROP COLUMN IF EXISTS next_reconcile_at,
    DROP COLUMN IF EXISTS link_state,
    DROP COLUMN IF EXISTS purpose;
