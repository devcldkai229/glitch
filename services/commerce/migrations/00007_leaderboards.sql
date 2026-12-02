-- Leaderboards made whole (GL-ADR-047): closed windows, their top 3 and the
-- Coin rewards paid to them. Live rankings stay derived from gift_sends (the
-- Redis read model is rebuilt from it); only the result of a CLOSED day /
-- week / month is stored, once, so the Hall of Fame and titles never change
-- after the fact.

-- +goose Up
ALTER TABLE commerce.ledger_transactions DROP CONSTRAINT chk_ledger_transactions_type,
    ADD CONSTRAINT chk_ledger_transactions_type CHECK (business_type IN
        ('DAILY_GRANT', 'GIFT_SEND', 'GIFT_REFUND', 'ADJUSTMENT', 'TOP_UP', 'LEADERBOARD_REWARD'));

-- One row per closed window and side, written by the closer in the same
-- transaction as its winners and rewards: the PK makes closing idempotent
-- across retries and relay replicas (a window with no gifts is closed too).
CREATE TABLE commerce.leaderboard_closures (
    period       text NOT NULL,
    side         text NOT NULL,
    window_start timestamptz NOT NULL,
    window_end   timestamptz NOT NULL,
    winners      smallint NOT NULL,
    closed_at    timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT pk_leaderboard_closures PRIMARY KEY (period, side, window_start),
    CONSTRAINT chk_leaderboard_closures_period CHECK (period IN ('day', 'week', 'month')),
    CONSTRAINT chk_leaderboard_closures_side CHECK (side IN ('RECEIVED', 'SENT')),
    CONSTRAINT chk_leaderboard_closures_window CHECK (window_end > window_start),
    CONSTRAINT chk_leaderboard_closures_winners CHECK (winners BETWEEN 0 AND 3)
);

-- Append-only: the top 3 of a closed window and the reward paid to each.
CREATE TABLE commerce.leaderboard_winners (
    id                    uuid PRIMARY KEY,
    period                text NOT NULL,
    side                  text NOT NULL,
    window_start          timestamptz NOT NULL,
    rank                  smallint NOT NULL,
    user_id               uuid NOT NULL,
    coins                 bigint NOT NULL,
    gifts                 bigint NOT NULL,
    reward_coins          bigint NOT NULL DEFAULT 0,
    ledger_transaction_id uuid,
    created_at            timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT fk_leaderboard_winners_closure FOREIGN KEY (period, side, window_start)
        REFERENCES commerce.leaderboard_closures (period, side, window_start),
    CONSTRAINT fk_leaderboard_winners_ledger FOREIGN KEY (ledger_transaction_id)
        REFERENCES commerce.ledger_transactions (id),
    -- Query: Hall of Fame — the latest closed windows of one period and side
    -- (WHERE period = $1 AND side = $2 AND window_start < $3 ORDER BY window_start DESC).
    CONSTRAINT uq_leaderboard_winners_slot UNIQUE (period, side, window_start, rank),
    CONSTRAINT chk_leaderboard_winners_rank CHECK (rank BETWEEN 1 AND 3),
    CONSTRAINT chk_leaderboard_winners_coins CHECK (coins > 0 AND gifts > 0 AND reward_coins >= 0)
);

-- Query: a person's titles — WHERE user_id = ANY($1) ORDER BY window_start DESC.
CREATE INDEX idx_leaderboard_winners_user ON commerce.leaderboard_winners (user_id, window_start DESC);

-- +goose Down
DROP TABLE IF EXISTS commerce.leaderboard_winners;
DROP TABLE IF EXISTS commerce.leaderboard_closures;
ALTER TABLE commerce.ledger_transactions DROP CONSTRAINT chk_ledger_transactions_type,
    ADD CONSTRAINT chk_ledger_transactions_type CHECK (business_type IN
        ('DAILY_GRANT', 'GIFT_SEND', 'GIFT_REFUND', 'ADJUSTMENT', 'TOP_UP'));
