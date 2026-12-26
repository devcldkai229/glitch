-- +goose Up
-- Full backfill (DRIFT-24): one row per channel, so a run over every community
-- can stop anywhere and continue. Kept apart from chunk_dirty_channels: tens of
-- thousands of old channels there would make new messages wait behind them.
CREATE TABLE search.backfill_channels (
    channel_id      uuid PRIMARY KEY,
    community_id    uuid NOT NULL,
    ai              boolean NOT NULL DEFAULT false,
    -- Lexical: messages with seq <= next_seq are in the index already.
    next_seq        bigint NOT NULL DEFAULT 0,
    indexed         bigint NOT NULL DEFAULT 0,
    lexical_done    timestamptz,
    -- Semantic: handed to the chunker's queue (which checks AI consent again).
    semantic_queued timestamptz,
    claimed_until   timestamptz,
    CONSTRAINT chk_backfill_channels_seq CHECK (next_seq >= 0 AND indexed >= 0)
);
-- Claim: WHERE lexical_done IS NULL ORDER BY channel_id LIMIT n FOR UPDATE SKIP LOCKED.
CREATE INDEX idx_backfill_channels_lexical_todo ON search.backfill_channels (channel_id) WHERE lexical_done IS NULL;
-- Feeder: AI channels indexed but not yet handed to the chunker.
CREATE INDEX idx_backfill_channels_semantic_todo ON search.backfill_channels (channel_id)
    WHERE ai AND lexical_done IS NOT NULL AND semantic_queued IS NULL;
-- Planning resumes after the highest community already planned.
CREATE INDEX idx_backfill_channels_community ON search.backfill_channels (community_id);

-- +goose Down
DROP TABLE IF EXISTS search.backfill_channels;
