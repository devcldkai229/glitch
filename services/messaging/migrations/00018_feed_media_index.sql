-- +goose NO TRANSACTION
-- +goose Up
-- Home highlights (GL-ADR-033): the latest messages with attachments of a
-- channel, newest first:
--   SELECT ... FROM messaging.messages
--    WHERE channel_id = $1 AND attachments_count > 0 AND deleted_at IS NULL
--    ORDER BY channel_seq DESC LIMIT n
-- Without it the query walks uq_messages_channel_seq backwards over every
-- text-only message. Partial: only messages that carry attachments.
--
-- First CONCURRENTLY migration of the repo: NO TRANSACTION (CREATE INDEX
-- CONCURRENTLY cannot run inside one), IF NOT EXISTS so a retry after an
-- interrupted build is safe (drop an INVALID leftover by hand first).
CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_messages_channel_media
    ON messaging.messages (channel_id, channel_seq DESC)
    WHERE attachments_count > 0 AND deleted_at IS NULL;

-- +goose Down
DROP INDEX CONCURRENTLY IF EXISTS messaging.idx_messages_channel_media;
