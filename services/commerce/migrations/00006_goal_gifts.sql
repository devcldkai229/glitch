-- +goose Up
-- Gift goals (GL-ADR-046 addendum): the host sets a goal as gifts — which
-- gifts and how many of each (up to 5) — and / or a Coin target. The goal is
-- reached when every part is. Progress stays derived from gift_sends.
ALTER TABLE commerce.live_goals ALTER COLUMN target_coins DROP NOT NULL;
ALTER TABLE commerce.live_goals DROP CONSTRAINT chk_live_goals_target;
ALTER TABLE commerce.live_goals ADD CONSTRAINT chk_live_goals_target
    CHECK (target_coins IS NULL OR target_coins BETWEEN 1 AND 10000000);

CREATE TABLE commerce.live_goal_items (
    goal_id     uuid NOT NULL REFERENCES commerce.live_goals (id) ON DELETE CASCADE,
    gift_id     uuid NOT NULL REFERENCES commerce.gift_definitions (id),
    target_qty  integer NOT NULL,
    position    smallint NOT NULL,
    PRIMARY KEY (goal_id, gift_id),
    CONSTRAINT chk_live_goal_items_qty CHECK (target_qty BETWEEN 1 AND 100000),
    CONSTRAINT chk_live_goal_items_position CHECK (position BETWEEN 0 AND 4)
);

-- +goose Down
DROP TABLE IF EXISTS commerce.live_goal_items;
DELETE FROM commerce.live_goals WHERE target_coins IS NULL;
ALTER TABLE commerce.live_goals DROP CONSTRAINT chk_live_goals_target;
ALTER TABLE commerce.live_goals ALTER COLUMN target_coins SET NOT NULL;
ALTER TABLE commerce.live_goals ADD CONSTRAINT chk_live_goals_target CHECK (target_coins BETWEEN 1 AND 10000000);
