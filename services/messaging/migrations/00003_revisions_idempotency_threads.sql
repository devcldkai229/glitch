-- +goose Up
CREATE TABLE messaging.message_revisions (
    id                    uuid PRIMARY KEY,
    message_id            uuid NOT NULL REFERENCES messaging.messages (id),
    revision              integer NOT NULL,
    editor_user_id        uuid,
    previous_body         text,
    new_body              text,
    edit_reason           text,
    edited_at             timestamptz NOT NULL,
    moderation_action_id  uuid,
    created_at            timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT uq_message_revisions_message_revision UNIQUE (message_id, revision)
);

CREATE TABLE messaging.message_idempotency_keys (
    id                 uuid PRIMARY KEY,
    channel_id         uuid NOT NULL,
    author_user_id     uuid NOT NULL,
    client_message_id  uuid NOT NULL,
    message_id         uuid REFERENCES messaging.messages (id),
    result_seq         bigint,
    request_hash       bytea,
    expires_at         timestamptz NOT NULL,
    created_at         timestamptz NOT NULL DEFAULT now(),
    updated_at         timestamptz NOT NULL DEFAULT now(),
    version            bigint NOT NULL DEFAULT 1,
    CONSTRAINT uq_message_idempotency_keys_dedup UNIQUE (
        channel_id, author_user_id, client_message_id
    )
);

CREATE INDEX idx_message_idempotency_keys_expires
    ON messaging.message_idempotency_keys (expires_at);

CREATE TABLE messaging.threads (
    id                  uuid PRIMARY KEY,
    community_id        uuid NOT NULL,
    channel_id          uuid NOT NULL,
    root_message_id     uuid NOT NULL REFERENCES messaging.messages (id),
    created_by_user_id  uuid NOT NULL,
    name                varchar(160),
    state               text NOT NULL DEFAULT 'OPEN',
    reply_count         bigint NOT NULL DEFAULT 0,
    last_reply_seq      bigint,
    archived_at         timestamptz,
    locked_at           timestamptz,
    created_at          timestamptz NOT NULL DEFAULT now(),
    updated_at          timestamptz NOT NULL DEFAULT now(),
    version             bigint NOT NULL DEFAULT 1,
    CONSTRAINT uq_threads_root_message_id UNIQUE (root_message_id),
    CONSTRAINT chk_threads_state CHECK (
        state IN ('OPEN', 'LOCKED', 'ARCHIVED')
    )
);

CREATE INDEX idx_threads_channel_state_updated
    ON messaging.threads (channel_id, state, updated_at DESC);

-- +goose Down
DROP TABLE IF EXISTS messaging.threads;
DROP TABLE IF EXISTS messaging.message_idempotency_keys;
DROP TABLE IF EXISTS messaging.message_revisions;
