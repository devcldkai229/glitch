-- Coin top-ups through the Payment Service as a saga (GL-ADR-053/054):
-- saga state (libs/go/platform/saga Schema) and the link from an order to
-- its payment intent. A refused card now closes the order as FAILED.

-- +goose Up
CREATE TABLE commerce.saga_instances (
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
CREATE INDEX idx_saga_instances_due ON commerce.saga_instances (next_at) WHERE state IN ('RUNNING', 'WAITING', 'COMPENSATING');

CREATE TABLE commerce.saga_steps (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    saga_id    uuid NOT NULL REFERENCES commerce.saga_instances (id),
    step       text NOT NULL,
    phase      text NOT NULL,
    outcome    text NOT NULL,
    error      text,
    created_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT chk_saga_steps_phase CHECK (phase IN ('DO', 'COMPENSATE')),
    CONSTRAINT chk_saga_steps_outcome CHECK (outcome IN ('OK', 'WAIT', 'RETRY', 'FAILED'))
);
-- Query: an instance's history (WHERE saga_id = $1 ORDER BY id).
CREATE INDEX idx_saga_steps_saga ON commerce.saga_steps (saga_id, id);

ALTER TABLE commerce.topup_orders ADD COLUMN payment_intent_id uuid,
    ADD CONSTRAINT uq_topup_orders_intent UNIQUE (payment_intent_id),
    DROP CONSTRAINT chk_topup_orders_state,
    ADD CONSTRAINT chk_topup_orders_state CHECK (state IN ('PENDING', 'PAID', 'CANCELLED', 'EXPIRED', 'FAILED'));

-- +goose Down
ALTER TABLE commerce.topup_orders DROP CONSTRAINT IF EXISTS chk_topup_orders_state,
    ADD CONSTRAINT chk_topup_orders_state CHECK (state IN ('PENDING', 'PAID', 'CANCELLED', 'EXPIRED')),
    DROP CONSTRAINT IF EXISTS uq_topup_orders_intent,
    DROP COLUMN IF EXISTS payment_intent_id;
DROP TABLE IF EXISTS commerce.saga_steps;
DROP TABLE IF EXISTS commerce.saga_instances;
