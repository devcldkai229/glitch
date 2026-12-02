-- +goose Up
-- Threads in 1:1 DMs (GL-ADR-031, owner request 2026-11-27). 00014 forbade a
-- thread_root_message_id on DM rows; a DM thread reply now keeps its
-- conversation scope (community NULL, direct_conversation_id = channel_id).
-- A thread row is scoped like its root: community XOR conversation.
--
-- Replacing a CHECK: DROP is a catalog change; the new one is added NOT VALID
-- (no scan under ACCESS EXCLUSIVE) and validated in 00017.
SET LOCAL lock_timeout = '5s';

ALTER TABLE messaging.messages DROP CONSTRAINT chk_messages_scope;
ALTER TABLE messaging.messages
    ADD CONSTRAINT chk_messages_scope CHECK (
        (community_id IS NOT NULL AND direct_conversation_id IS NULL)
        OR (community_id IS NULL
            AND direct_conversation_id IS NOT NULL
            AND channel_id = direct_conversation_id)
    ) NOT VALID;

ALTER TABLE messaging.threads ALTER COLUMN community_id DROP NOT NULL;
ALTER TABLE messaging.threads ADD COLUMN direct_conversation_id uuid;
ALTER TABLE messaging.threads
    ADD CONSTRAINT fk_threads_direct_conversation
    FOREIGN KEY (direct_conversation_id) REFERENCES messaging.direct_conversations (id) NOT VALID;
ALTER TABLE messaging.threads
    ADD CONSTRAINT chk_threads_scope CHECK (
        (community_id IS NOT NULL AND direct_conversation_id IS NULL)
        OR (community_id IS NULL AND direct_conversation_id IS NOT NULL AND channel_id = direct_conversation_id)
    ) NOT VALID;
-- No new index: DM threads are read by channel_id (idx_threads_channel_state_updated)
-- and by root (uq_threads_root_message_id), like community threads.

-- +goose Down
ALTER TABLE messaging.threads DROP CONSTRAINT IF EXISTS chk_threads_scope;
ALTER TABLE messaging.threads DROP CONSTRAINT IF EXISTS fk_threads_direct_conversation;
ALTER TABLE messaging.threads DROP COLUMN IF EXISTS direct_conversation_id;
ALTER TABLE messaging.messages DROP CONSTRAINT IF EXISTS chk_messages_scope;
ALTER TABLE messaging.messages
    ADD CONSTRAINT chk_messages_scope CHECK (
        (community_id IS NOT NULL AND direct_conversation_id IS NULL)
        OR (community_id IS NULL
            AND direct_conversation_id IS NOT NULL
            AND channel_id = direct_conversation_id
            AND thread_root_message_id IS NULL)
    ) NOT VALID;
