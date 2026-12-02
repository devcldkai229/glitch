-- +goose Up
-- Search (AI-2, GL-ADR-029). Elasticsearch holds the projections
-- (glitch-messages*, glitch-chunks*); these tables hold the indexing
-- bookkeeping, the chunk ledger and the RAG audit. Everything here can be
-- rebuilt from Messaging except the audit and feedback.

-- One row per message seen by the indexer. Guards against stale events
-- (only a newer content_revision moves it; TOMBSTONED is terminal, F-018).
CREATE TABLE search.search_projection_ledger (
    message_id        uuid PRIMARY KEY,
    community_id      uuid NOT NULL,
    channel_id        uuid NOT NULL,
    author_id         uuid,
    seq               bigint NOT NULL,
    content_revision  integer NOT NULL,
    status            text NOT NULL,
    last_event_id     uuid NOT NULL,
    indexed_at        timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT chk_search_projection_ledger_status CHECK (status IN ('ACTIVE', 'TOMBSTONED'))
);
-- Channel purge (channel.deleted) and author purge (channel + author filter) by channel.
CREATE INDEX idx_search_projection_ledger_channel_seq ON search.search_projection_ledger (channel_id, seq);
-- community.deleting deletes by community.
CREATE INDEX idx_search_projection_ledger_community ON search.search_projection_ledger (community_id);

-- Channels whose windows must be (re)built. min_seq is the lowest changed
-- seq; lexical=true also re-indexes the message projection (backfill).
-- A worker claims a row with a lease (claimed_until) instead of holding a
-- transaction across Messaging/embedding calls; version changes on every new
-- mark, so finishing a claim only deletes the row if nothing changed since.
CREATE TABLE search.chunk_dirty_channels (
    channel_id     uuid PRIMARY KEY,
    community_id   uuid NOT NULL,
    min_seq        bigint NOT NULL,
    lexical        boolean NOT NULL DEFAULT false,
    attempts       integer NOT NULL DEFAULT 0,
    version        bigint NOT NULL DEFAULT 1,
    dirty_since    timestamptz NOT NULL DEFAULT now(),
    claimed_until  timestamptz,
    CONSTRAINT chk_chunk_dirty_channels_min_seq CHECK (min_seq >= 0)
);
-- Claim query: WHERE dirty_since < now() - debounce AND lease free
-- ORDER BY dirty_since LIMIT n FOR UPDATE SKIP LOCKED.
CREATE INDEX idx_chunk_dirty_channels_due ON search.chunk_dirty_channels (dirty_since);

-- Chunk ledger: lets the chunker skip unchanged windows (content_hash) and
-- find the windows touching a changed seq without asking Elasticsearch.
CREATE TABLE search.knowledge_chunks (
    id               uuid PRIMARY KEY,
    community_id     uuid NOT NULL,
    channel_id       uuid NOT NULL,
    thread_root_id   uuid,
    seq_from         bigint NOT NULL,
    seq_to           bigint NOT NULL,
    message_ids      uuid[] NOT NULL,
    content_hash     bytea NOT NULL,
    index_name       text NOT NULL,
    created_at       timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT uq_knowledge_chunks_window UNIQUE NULLS NOT DISTINCT (index_name, channel_id, thread_root_id, seq_from),
    CONSTRAINT chk_knowledge_chunks_seq CHECK (seq_to >= seq_from)
);
-- Rebuild lookup: chunks of a channel with seq_to >= X (and the last chunk).
CREATE INDEX idx_knowledge_chunks_channel_seq_to ON search.knowledge_chunks (channel_id, seq_to DESC);
-- Consent withdrawal / community deletion drop all chunks of a community.
CREATE INDEX idx_knowledge_chunks_community ON search.knowledge_chunks (community_id);

-- Which physical index an alias serves; the query embedding model always
-- comes from the ACTIVE row (changing the model = new index + reindex).
CREATE TABLE search.search_index_definitions (
    index_name   text PRIMARY KEY,
    alias        text NOT NULL,
    embed_model  text,
    dimensions   integer,
    state        text NOT NULL,
    created_at   timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT chk_search_index_definitions_state CHECK (state IN ('BUILDING', 'ACTIVE', 'RETIRED'))
);
CREATE UNIQUE INDEX uq_search_index_definitions_active ON search.search_index_definitions (alias) WHERE state = 'ACTIVE';

-- RAG audit. question_text/answer_text are nulled after 30 days (retention
-- sweep by created_at); hashes and counters stay for quality metrics.
CREATE TABLE search.rag_query_audit (
    id              uuid PRIMARY KEY,
    user_id         uuid NOT NULL,
    community_id    uuid NOT NULL,
    question_text   text,
    question_hash   bytea NOT NULL,
    state           text NOT NULL,
    reason          text,
    answer_text     text,
    provider        text,
    model_id        text,
    prompt_version  text,
    input_tokens    integer,
    output_tokens   integer,
    first_token_ms  integer,
    total_ms        integer,
    cached          boolean NOT NULL DEFAULT false,
    created_at      timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT chk_rag_query_audit_state CHECK (state IN ('ANSWERED', 'ABSTAINED', 'DENIED', 'FAILED', 'CANCELLED'))
);
CREATE INDEX idx_rag_query_audit_community_created ON search.rag_query_audit (community_id, created_at DESC);
-- Account erasure deletes a user's questions.
CREATE INDEX idx_rag_query_audit_user ON search.rag_query_audit (user_id);
-- Retention sweep on an append-mostly table.
CREATE INDEX idx_rag_query_audit_created_brin ON search.rag_query_audit USING brin (created_at);

CREATE TABLE search.rag_answer_citations (
    query_id     uuid NOT NULL REFERENCES search.rag_query_audit (id) ON DELETE CASCADE,
    ordinal      smallint NOT NULL,
    message_id   uuid NOT NULL,
    channel_id   uuid NOT NULL,
    PRIMARY KEY (query_id, ordinal)
);

CREATE TABLE search.rag_feedback (
    query_id    uuid NOT NULL REFERENCES search.rag_query_audit (id) ON DELETE CASCADE,
    user_id     uuid NOT NULL,
    rating      smallint NOT NULL,
    issue_type  text,
    created_at  timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (query_id, user_id),
    CONSTRAINT chk_rag_feedback_rating CHECK (rating IN (-1, 1)),
    CONSTRAINT chk_rag_feedback_issue CHECK (issue_type IS NULL OR issue_type IN ('WRONG', 'OUTDATED', 'MISSING_CITATION', 'UNAUTHORIZED'))
);

-- Consumer dedupe by event id (SQS is at-least-once). Swept after 7 days.
CREATE TABLE search.processed_events (
    event_id      uuid PRIMARY KEY,
    processed_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX idx_processed_events_processed_brin ON search.processed_events USING brin (processed_at);

-- +goose Down
DROP TABLE IF EXISTS search.processed_events;
DROP TABLE IF EXISTS search.rag_feedback;
DROP TABLE IF EXISTS search.rag_answer_citations;
DROP TABLE IF EXISTS search.rag_query_audit;
DROP TABLE IF EXISTS search.search_index_definitions;
DROP TABLE IF EXISTS search.knowledge_chunks;
DROP TABLE IF EXISTS search.chunk_dirty_channels;
DROP TABLE IF EXISTS search.search_projection_ledger;
