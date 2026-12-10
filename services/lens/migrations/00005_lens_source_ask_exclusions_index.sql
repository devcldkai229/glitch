-- +goose NO TRANSACTION
-- +goose Up
-- Serves Store.ask_exclusions, once per Quick Ask (S2):
--   SELECT id, kind, sensitivity FROM lens.sources
--    WHERE channel_id = $1
--      AND (state IN ('PAUSED', 'ERROR', 'REVOKED', 'REMOVING')
--           OR (kind <> 'ATTACHMENT' AND sensitivity = 'PRIVATE'))
--    ORDER BY updated_at DESC LIMIT $2
-- idx_sources_channel_id would walk every source of the channel (thousands of
-- attachments in a busy one); this partial index holds only the few rows the
-- ask excludes. The predicate repeats the query's text so the planner can use it.
CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_sources_ask_exclusions ON lens.sources (channel_id, updated_at DESC)
    WHERE state IN ('PAUSED', 'ERROR', 'REVOKED', 'REMOVING')
       OR (kind <> 'ATTACHMENT' AND sensitivity = 'PRIVATE');

-- +goose Down
DROP INDEX CONCURRENTLY IF EXISTS lens.idx_sources_ask_exclusions;
