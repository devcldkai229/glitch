-- +goose Up
-- Invite-a-friend shares of a live broadcast (owner request 2026-11-30).
-- One row per (broadcast, sharer, channel) with a counter, so a user tapping
-- "copy link" ten times is one sharer and ten shares, and the table stays
-- bounded by (viewers × channels) per broadcast. share_count on the broadcast
-- is the total, moved in the same transaction.
CREATE TABLE broadcast.broadcast_shares (
    broadcast_id   uuid NOT NULL REFERENCES broadcast.broadcasts (id),
    user_id        uuid NOT NULL,
    channel        text NOT NULL,
    times          integer NOT NULL DEFAULT 1,
    first_at       timestamptz NOT NULL DEFAULT now(),
    last_at        timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (broadcast_id, user_id, channel),
    CONSTRAINT chk_broadcast_shares_channel CHECK (channel IN ('COPY_LINK', 'NATIVE')),
    CONSTRAINT chk_broadcast_shares_times CHECK (times > 0)
);

ALTER TABLE broadcast.broadcasts ADD COLUMN share_count bigint NOT NULL DEFAULT 0;

-- +goose Down
ALTER TABLE broadcast.broadcasts DROP COLUMN share_count;
DROP TABLE IF EXISTS broadcast.broadcast_shares;
