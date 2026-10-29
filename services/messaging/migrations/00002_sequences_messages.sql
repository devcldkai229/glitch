-- +goose Up
CREATE TABLE messaging.channel_sequences (
    id                 uuid PRIMARY KEY,
    channel_id         uuid NOT NULL,
    community_id       uuid NOT NULL,
    last_seq           bigint NOT NULL DEFAULT 0,
    epoch              integer NOT NULL DEFAULT 0,
    updated_at_source  timestamptz,
    created_at         timestamptz NOT NULL DEFAULT now(),
    updated_at         timestamptz NOT NULL DEFAULT now(),
    version            bigint NOT NULL DEFAULT 1,
    CONSTRAINT uq_channel_sequences_channel_id UNIQUE (channel_id),
    CONSTRAINT chk_channel_sequences_last_seq CHECK (last_seq >= 0)
);

CREATE TABLE messaging.messages (
    id                     uuid PRIMARY KEY,
    community_id           uuid NOT NULL,
    channel_id             uuid NOT NULL,
    channel_seq            bigint NOT NULL,
    author_user_id         uuid,
    client_message_id      uuid,
    body_text              text,
    body_format            text NOT NULL DEFAULT 'PLAIN',
    reply_to_message_id    uuid,
    thread_root_message_id uuid,
    kind                   text NOT NULL DEFAULT 'USER',
    status                 text NOT NULL DEFAULT 'ACTIVE',
    content_revision       integer NOT NULL DEFAULT 1,
    edited_at              timestamptz,
    deleted_at             timestamptz,
    delete_reason          text,
    pinned_at              timestamptz,
    attachments_count      smallint NOT NULL DEFAULT 0,
    expires_at             timestamptz,
    moderation_state       text NOT NULL DEFAULT 'VISIBLE',
    created_at             timestamptz NOT NULL DEFAULT now(),
    updated_at             timestamptz NOT NULL DEFAULT now(),
    version                bigint NOT NULL DEFAULT 1,
    CONSTRAINT uq_messages_id UNIQUE (id),
    CONSTRAINT uq_messages_channel_seq UNIQUE (channel_id, channel_seq),
    CONSTRAINT uq_messages_client_dedup UNIQUE (channel_id, author_user_id, client_message_id),
    CONSTRAINT chk_messages_body_format CHECK (
        body_format IN ('PLAIN', 'MARKDOWN')
    ),
    CONSTRAINT chk_messages_kind CHECK (
        kind IN ('USER', 'SYSTEM', 'BOT')
    ),
    CONSTRAINT chk_messages_status CHECK (
        status IN ('ACTIVE', 'DELETED', 'HIDDEN')
    ),
    CONSTRAINT chk_messages_delete_reason CHECK (
        delete_reason IS NULL OR delete_reason IN ('USER', 'MODERATOR', 'RETENTION', 'LEGAL')
    ),
    CONSTRAINT chk_messages_moderation_state CHECK (
        moderation_state IN ('VISIBLE', 'PENDING', 'RESTRICTED')
    ),
    CONSTRAINT fk_messages_reply_to FOREIGN KEY (reply_to_message_id)
        REFERENCES messaging.messages (id),
    CONSTRAINT fk_messages_thread_root FOREIGN KEY (thread_root_message_id)
        REFERENCES messaging.messages (id)
);

CREATE INDEX idx_messages_author_created
    ON messaging.messages (author_user_id, created_at DESC);

-- +goose Down
DROP TABLE IF EXISTS messaging.messages;
DROP TABLE IF EXISTS messaging.channel_sequences;
