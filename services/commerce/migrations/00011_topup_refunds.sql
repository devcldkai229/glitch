-- Top-up orders that end in a refund (GL-ADR-058): the money was collected
-- but the order could not be (or was no longer) fulfilled — the saga gave up
-- after the payment succeeded, or the payment arrived after the order was
-- closed. A closed order never reopens; its late money is refunded.

-- +goose Up
SET LOCAL lock_timeout = '5s';
ALTER TABLE commerce.topup_orders
    ADD COLUMN refund_reason text,
    DROP CONSTRAINT chk_topup_orders_state,
    ADD CONSTRAINT chk_topup_orders_state CHECK (state IN ('PENDING', 'PAID', 'CANCELLED', 'EXPIRED', 'FAILED', 'REFUNDED'));

-- RetryForever saga steps log STUCK once they pass MaxAttempts.
ALTER TABLE commerce.saga_steps
    DROP CONSTRAINT chk_saga_steps_outcome,
    ADD CONSTRAINT chk_saga_steps_outcome CHECK (outcome IN ('OK', 'WAIT', 'RETRY', 'STUCK', 'FAILED'));

-- Query: orphan sweep — PENDING orders older than a cutoff with no saga yet
-- (WHERE state = 'PENDING' AND created_at < $1 AND NOT EXISTS saga ORDER BY created_at LIMIT n).
CREATE INDEX idx_topup_orders_pending ON commerce.topup_orders (created_at) WHERE state = 'PENDING';

-- +goose Down
ALTER TABLE commerce.saga_steps
    DROP CONSTRAINT IF EXISTS chk_saga_steps_outcome,
    ADD CONSTRAINT chk_saga_steps_outcome CHECK (outcome IN ('OK', 'WAIT', 'RETRY', 'FAILED'));
DROP INDEX IF EXISTS commerce.idx_topup_orders_pending;
ALTER TABLE commerce.topup_orders
    DROP CONSTRAINT IF EXISTS chk_topup_orders_state,
    ADD CONSTRAINT chk_topup_orders_state CHECK (state IN ('PENDING', 'PAID', 'CANCELLED', 'EXPIRED', 'FAILED')),
    DROP COLUMN IF EXISTS refund_reason;
