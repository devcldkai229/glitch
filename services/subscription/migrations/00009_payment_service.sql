-- Invoices are paid through the Payment Service (GL-ADR-059, phase 2 of
-- GL-ADR-053): each payment attempt is an order whose money is collected by
-- a payment intent (owner_ref = attempt id), driven by the saga
-- invoicepay.v1 (state below, libs/go/platform/saga Schema). Saved cards
-- move to the Payment Service's vault: payment_attempts.payment_method_id
-- now names a payment.payment_methods row (no FK across schemas), and
-- subscription.payment_methods is no longer written (kept, forward-only).
-- An attempt whose money came back is REFUNDED (the invoice was already
-- paid, the saga gave up, or the payment arrived after the attempt closed).

-- +goose Up
SET LOCAL lock_timeout = '5s';

CREATE TABLE subscription.saga_instances (
    id          uuid PRIMARY KEY,
    saga        text NOT NULL,
    state       text NOT NULL,
    step        smallint NOT NULL DEFAULT 0,
    data        jsonb NOT NULL,
    attempts    integer NOT NULL DEFAULT 0,
    next_at     timestamptz NOT NULL,
    deadline    timestamptz,
    last_error  text,
    lease_owner text,
    lease_until timestamptz,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),
    version     bigint NOT NULL DEFAULT 1,
    CONSTRAINT chk_saga_instances_state CHECK (state IN ('RUNNING', 'WAITING', 'COMPENSATING', 'COMPLETED', 'COMPENSATED', 'FAILED'))
);
-- Query: Claim — due, unfinished instances (WHERE state IN (…) AND next_at <= now ORDER BY next_at).
CREATE INDEX idx_saga_instances_due ON subscription.saga_instances (next_at) WHERE state IN ('RUNNING', 'WAITING', 'COMPENSATING');

CREATE TABLE subscription.saga_steps (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    saga_id    uuid NOT NULL REFERENCES subscription.saga_instances (id),
    step       text NOT NULL,
    phase      text NOT NULL,
    outcome    text NOT NULL,
    error      text,
    created_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT chk_saga_steps_phase CHECK (phase IN ('DO', 'COMPENSATE')),
    CONSTRAINT chk_saga_steps_outcome CHECK (outcome IN ('OK', 'WAIT', 'RETRY', 'STUCK', 'FAILED'))
);
-- Query: an instance's history (WHERE saga_id = $1 ORDER BY id).
CREATE INDEX idx_saga_steps_saga ON subscription.saga_steps (saga_id, id);

ALTER TABLE subscription.payment_attempts
    DROP CONSTRAINT IF EXISTS payment_attempts_payment_method_id_fkey,
    ADD COLUMN payment_intent_id uuid,
    ADD COLUMN refund_reason text,
    ADD CONSTRAINT uq_payment_attempts_intent UNIQUE (payment_intent_id),
    DROP CONSTRAINT chk_payment_attempts_status,
    ADD CONSTRAINT chk_payment_attempts_status CHECK (status IN ('PENDING', 'SUCCEEDED', 'FAILED', 'EXPIRED', 'CANCELLED', 'REFUNDED'));

-- Query: orphan sweep — PENDING attempts older than a cutoff without a saga
-- (WHERE status = 'PENDING' AND created_at < $1 AND NOT EXISTS saga ORDER BY created_at).
CREATE INDEX idx_payment_attempts_pending ON subscription.payment_attempts (created_at) WHERE status = 'PENDING';

COMMENT ON TABLE subscription.payment_methods IS 'Deprecated (GL-ADR-059): saved cards live in payment.payment_methods; not written any more.';

-- +goose Down
COMMENT ON TABLE subscription.payment_methods IS NULL;
DROP INDEX IF EXISTS subscription.idx_payment_attempts_pending;
ALTER TABLE subscription.payment_attempts
    DROP CONSTRAINT IF EXISTS chk_payment_attempts_status,
    ADD CONSTRAINT chk_payment_attempts_status CHECK (status IN ('PENDING', 'SUCCEEDED', 'FAILED', 'EXPIRED', 'CANCELLED')),
    DROP CONSTRAINT IF EXISTS uq_payment_attempts_intent,
    DROP COLUMN IF EXISTS refund_reason,
    DROP COLUMN IF EXISTS payment_intent_id;
DROP TABLE IF EXISTS subscription.saga_steps;
DROP TABLE IF EXISTS subscription.saga_instances;
