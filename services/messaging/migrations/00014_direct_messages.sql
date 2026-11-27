-- +goose Up
-- Direct messages, 1:1 only (GL-ADR-031). A conversation is a message stream
-- like a channel: its id is the channel_id of its messages, so sequences
-- (channel_sequences), read cursors, idempotency, reactions, pins and stickers
-- work unchanged. Messages of a conversation have community_id NULL and
-- direct_conversation_id = channel_id. No threads in DMs.
--
-- User ids come from Identity (no cross-schema FK). Messaging authorizes a
-- DM itself: both participants, not blocked, allow_dm (checked through
-- Identity), never through Community. DMs are not indexed by Search or used
-- by AI (owner decision 2026-11-27).

SET LOCAL lock_timeout = '5s';

CREATE TABLE messaging.direct_conversations (
    id                    uuid PRIMARY KEY,
    user_low_id           uuid NOT NULL,
    user_high_id          uuid NOT NULL,
    created_by_user_id    uuid NOT NULL,
    last_message_id       uuid,
    last_message_at       timestamptz,
    -- Per-participant state. A 1:1 conversation has exactly two sides, so the
    -- columns live on the row (no join for the inbox, integrity by CHECK).
    -- hidden_at: "close DM"; the conversation reappears when a newer message
    -- arrives (last_message_at > hidden_at).
    low_hidden_at         timestamptz,
    high_hidden_at        timestamptz,
    low_muted_until       timestamptz,
    high_muted_until      timestamptz,
    created_at            timestamptz NOT NULL DEFAULT now(),
    updated_at            timestamptz NOT NULL DEFAULT now(),
    version               bigint NOT NULL DEFAULT 1,
    CONSTRAINT uq_direct_conversations_pair UNIQUE (user_low_id, user_high_id),
    CONSTRAINT chk_direct_conversations_pair_order CHECK (user_low_id < user_high_id),
    CONSTRAINT chk_direct_conversations_creator CHECK (created_by_user_id IN (user_low_id, user_high_id)),
    CONSTRAINT chk_direct_conversations_last_message CHECK ((last_message_id IS NULL) = (last_message_at IS NULL))
);

-- Inbox: a user's conversations by latest activity, keyset on
-- (last_message_at, id). A user sits on either side of the pair, so the query
-- is a UNION ALL of both sides, each with ORDER BY ... LIMIT n; these two
-- indexes make each branch an ordered index scan. Conversations without a
-- message yet (last_message_at NULL) sort last and are not shown in the inbox.
-- uq_direct_conversations_pair serves "open the DM with X" (pair lookup).
CREATE INDEX idx_direct_conversations_low_activity
    ON messaging.direct_conversations (user_low_id, last_message_at DESC, id DESC)
    WHERE last_message_at IS NOT NULL;
CREATE INDEX idx_direct_conversations_high_activity
    ON messaging.direct_conversations (user_high_id, last_message_at DESC, id DESC)
    WHERE last_message_at IS NOT NULL;

-- Messages: a DM row has no community. Dropping NOT NULL is a catalog change
-- (no rewrite, no scan). The scope CHECK and the FK are added NOT VALID and
-- validated in 00015, after this migration's ACCESS EXCLUSIVE lock is gone.
ALTER TABLE messaging.messages ALTER COLUMN community_id DROP NOT NULL;
ALTER TABLE messaging.messages ADD COLUMN direct_conversation_id uuid;
ALTER TABLE messaging.messages
    ADD CONSTRAINT fk_messages_direct_conversation
    FOREIGN KEY (direct_conversation_id) REFERENCES messaging.direct_conversations (id) NOT VALID;
ALTER TABLE messaging.messages
    ADD CONSTRAINT chk_messages_scope CHECK (
        (community_id IS NOT NULL AND direct_conversation_id IS NULL)
        OR (community_id IS NULL
            AND direct_conversation_id IS NOT NULL
            AND channel_id = direct_conversation_id
            AND thread_root_message_id IS NULL)
    ) NOT VALID;
-- No index on messages.direct_conversation_id: DM history is read by
-- channel_id (= conversation id) through uq_messages_channel_seq, and
-- conversations are never deleted (the FK needs no referencing-side index).

-- The stream's sequence row has no community either.
ALTER TABLE messaging.channel_sequences ALTER COLUMN community_id DROP NOT NULL;

-- Attachments in DMs: an upload is scoped to a community or to a conversation.
ALTER TABLE messaging.uploaded_assets ALTER COLUMN community_id DROP NOT NULL;
ALTER TABLE messaging.uploaded_assets ADD COLUMN direct_conversation_id uuid;
ALTER TABLE messaging.uploaded_assets
    ADD CONSTRAINT fk_uploaded_assets_direct_conversation
    FOREIGN KEY (direct_conversation_id) REFERENCES messaging.direct_conversations (id) NOT VALID;
ALTER TABLE messaging.uploaded_assets
    ADD CONSTRAINT chk_uploaded_assets_scope CHECK (
        (community_id IS NOT NULL) <> (direct_conversation_id IS NOT NULL)
    ) NOT VALID;

-- +goose Down
ALTER TABLE messaging.uploaded_assets DROP CONSTRAINT IF EXISTS chk_uploaded_assets_scope;
ALTER TABLE messaging.uploaded_assets DROP CONSTRAINT IF EXISTS fk_uploaded_assets_direct_conversation;
ALTER TABLE messaging.uploaded_assets DROP COLUMN IF EXISTS direct_conversation_id;
ALTER TABLE messaging.messages DROP CONSTRAINT IF EXISTS chk_messages_scope;
ALTER TABLE messaging.messages DROP CONSTRAINT IF EXISTS fk_messages_direct_conversation;
ALTER TABLE messaging.messages DROP COLUMN IF EXISTS direct_conversation_id;
-- NOT NULL is restored only when no DM rows exist (local resets).
DELETE FROM messaging.channel_sequences WHERE community_id IS NULL;
ALTER TABLE messaging.channel_sequences ALTER COLUMN community_id SET NOT NULL;
ALTER TABLE messaging.messages ALTER COLUMN community_id SET NOT NULL;
ALTER TABLE messaging.uploaded_assets ALTER COLUMN community_id SET NOT NULL;
DROP TABLE IF EXISTS messaging.direct_conversations;
