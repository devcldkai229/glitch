-- +goose Up
-- GLITCH Live engagement (GL-ADR-046): a gift goal per live, top supporters
-- and the daily / weekly gift leaderboards. Everything derives from
-- gift_sends (the ledger's gift rows); refunded sends never count.

-- One goal at a time per broadcast, set by its host. Progress is the coins
-- of committed gifts to the broadcast since started_at (not stored).
CREATE TABLE commerce.live_goals (
    id            uuid PRIMARY KEY,
    broadcast_id  uuid NOT NULL,
    host_id       uuid NOT NULL,
    title         text NOT NULL,
    target_coins  bigint NOT NULL,
    state         text NOT NULL DEFAULT 'ACTIVE',
    started_at    timestamptz NOT NULL,
    ended_at      timestamptz,
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now(),
    version       bigint NOT NULL DEFAULT 1,
    CONSTRAINT chk_live_goals_title CHECK (char_length(title) BETWEEN 1 AND 60),
    CONSTRAINT chk_live_goals_target CHECK (target_coins BETWEEN 1 AND 10000000),
    CONSTRAINT chk_live_goals_state CHECK (state IN ('ACTIVE', 'ENDED')),
    CONSTRAINT chk_live_goals_ended CHECK ((state = 'ENDED') = (ended_at IS NOT NULL))
);
-- Query: the active goal of a broadcast; also enforces one active goal.
CREATE UNIQUE INDEX uq_live_goals_active ON commerce.live_goals (broadcast_id) WHERE state = 'ACTIVE';

-- Query: leaderboards — committed sends in [from, to) grouped by sender or
-- recipient, summing total_units. Partial (refunds never count) and covering
-- (index-only scan of one day or week). Goal progress and top supporters use
-- idx_gift_sends_broadcast (broadcast_id, created_at).
CREATE INDEX idx_gift_sends_committed_created ON commerce.gift_sends (created_at)
    INCLUDE (sender_id, recipient_id, total_units, quantity) WHERE state = 'COMMITTED';

-- +goose Down
DROP INDEX IF EXISTS commerce.idx_gift_sends_committed_created;
DROP TABLE IF EXISTS commerce.live_goals;
