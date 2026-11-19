-- +goose Up
-- MX-1 deferred: uq_messages_id UNIQUE(id) is redundant with PK, but child FKs
-- currently depend on that unique constraint. Dropping it requires coordinated
-- FK retarget (PK must remain the sole referent). Revisit with EXPLAIN + FK audit.

-- MX-2 read_cursors: không có access pattern; cho phép HOT update
DROP INDEX messaging.idx_read_cursors_channel_last_read;
ALTER TABLE messaging.read_cursors SET (fillfactor = 80);

-- MX-3 reactor list keyset, index-only
DROP INDEX messaging.idx_message_reactions_message_emoji_active;
CREATE INDEX idx_message_reactions_reactors
    ON messaging.message_reactions (message_id, emoji_key, user_id) WHERE active;

-- MX-4 scanner + janitor: chỉ index tập đang cần xử lý
DROP INDEX messaging.idx_uploaded_assets_scan_created;
CREATE INDEX idx_uploaded_assets_scan_pending
    ON messaging.uploaded_assets (created_at) WHERE scan_state = 'PENDING';
CREATE INDEX idx_uploaded_assets_unattached
    ON messaging.uploaded_assets (created_at) WHERE upload_state IN ('INITIATED', 'UPLOADED');

-- MX-5 thread list keyset tie-break
DROP INDEX messaging.idx_threads_channel_state_updated;
CREATE INDEX idx_threads_channel_state_updated
    ON messaging.threads (channel_id, state, updated_at DESC, id DESC);

-- MX-6 thread replies
CREATE INDEX idx_messages_thread_replies
    ON messaging.messages (thread_root_message_id, channel_seq)
    WHERE thread_root_message_id IS NOT NULL;

ALTER TABLE messaging.channel_sequences SET (fillfactor = 50);
ALTER TABLE messaging.message_reaction_counts SET (fillfactor = 70);
ALTER TABLE messaging.threads SET (fillfactor = 80);

-- Outbox (event-backbone §2.1, §2.4)
UPDATE messaging.outbox_events SET next_attempt_at = created_at WHERE next_attempt_at IS NULL;
ALTER TABLE messaging.outbox_events
    ALTER COLUMN next_attempt_at SET DEFAULT now(),
    ALTER COLUMN next_attempt_at SET NOT NULL;
CREATE INDEX idx_messaging_outbox_created_brin ON messaging.outbox_events USING brin (created_at);

-- +goose Down
DROP INDEX IF EXISTS messaging.idx_messaging_outbox_created_brin;
ALTER TABLE messaging.outbox_events ALTER COLUMN next_attempt_at DROP NOT NULL;
ALTER TABLE messaging.outbox_events ALTER COLUMN next_attempt_at DROP DEFAULT;

ALTER TABLE messaging.threads RESET (fillfactor);
ALTER TABLE messaging.message_reaction_counts RESET (fillfactor);
ALTER TABLE messaging.channel_sequences RESET (fillfactor);

DROP INDEX IF EXISTS messaging.idx_messages_thread_replies;
DROP INDEX IF EXISTS messaging.idx_threads_channel_state_updated;
CREATE INDEX idx_threads_channel_state_updated
    ON messaging.threads (channel_id, state, updated_at DESC);

DROP INDEX IF EXISTS messaging.idx_uploaded_assets_unattached;
DROP INDEX IF EXISTS messaging.idx_uploaded_assets_scan_pending;
CREATE INDEX idx_uploaded_assets_scan_created
    ON messaging.uploaded_assets (scan_state, created_at);

DROP INDEX IF EXISTS messaging.idx_message_reactions_reactors;
CREATE INDEX idx_message_reactions_message_emoji_active
    ON messaging.message_reactions (message_id, emoji_key) WHERE active;

ALTER TABLE messaging.read_cursors RESET (fillfactor);
CREATE INDEX idx_read_cursors_channel_last_read
    ON messaging.read_cursors (channel_id, last_read_seq);
