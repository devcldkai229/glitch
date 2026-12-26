-- +goose NO TRANSACTION
-- +goose Up
-- Serves the message.deleted consumer (S1):
--   SELECT id FROM lens.sources
--    WHERE message_id = ANY($1) AND kind = 'ATTACHMENT' AND state <> 'REMOVING'
-- Partial: GitHub and URL sources never carry a message id. CONCURRENTLY so
-- the sources table keeps taking writes while the index builds.
CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_sources_message ON lens.sources (message_id)
    WHERE message_id IS NOT NULL;

-- +goose Down
DROP INDEX CONCURRENTLY IF EXISTS lens.idx_sources_message;
