-- +goose Up
-- AI-3 Q&A (docs/architecture/ai/ai-qa-agent-service.md §4). Schema qa is
-- owned by services/qa; cross-context references are stable ids only.

CREATE TABLE qa.channel_configs (
    channel_id      uuid PRIMARY KEY,
    community_id    uuid NOT NULL,
    mode            text NOT NULL,
    min_confidence  numeric(3,2) NOT NULL DEFAULT 0.70,
    public_delay_s  integer NOT NULL DEFAULT 120,
    updated_by      uuid NOT NULL,
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now(),
    version         bigint NOT NULL DEFAULT 1,
    CONSTRAINT chk_channel_configs_mode CHECK (mode IN ('OFF', 'SUGGEST', 'PUBLIC_REPLY')),
    CONSTRAINT chk_channel_configs_min_confidence CHECK (min_confidence BETWEEN 0.30 AND 0.99),
    CONSTRAINT chk_channel_configs_public_delay_s CHECK (public_delay_s BETWEEN 0 AND 3600)
);
-- Detector: SELECT ... WHERE mode <> 'OFF' (every poll); stats per community.
CREATE INDEX idx_channel_configs_active ON qa.channel_configs (community_id) WHERE mode <> 'OFF';

-- Pull mode only (§3.1): last message seq the detector has seen per channel.
CREATE TABLE qa.channel_cursors (
    channel_id     uuid PRIMARY KEY,
    last_seen_seq  bigint NOT NULL DEFAULT 0,
    updated_at     timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE qa.questions (
    message_id          uuid PRIMARY KEY,
    community_id        uuid NOT NULL,
    channel_id          uuid NOT NULL,
    asker_id            uuid NOT NULL,
    seq                 bigint NOT NULL,
    mode                text NOT NULL,
    detect_score        numeric(3,2) NOT NULL,
    state               text NOT NULL,
    skip_reason         text,
    due_at              timestamptz NOT NULL,
    attempts            smallint NOT NULL DEFAULT 0,
    lease_until         timestamptz,
    resolved_answer_ids uuid[],
    created_at          timestamptz NOT NULL DEFAULT now(),
    updated_at          timestamptz NOT NULL DEFAULT now(),
    version             bigint NOT NULL DEFAULT 1,
    CONSTRAINT chk_questions_mode CHECK (mode IN ('SUGGEST', 'PUBLIC_REPLY')),
    CONSTRAINT chk_questions_state CHECK (state IN ('DETECTED', 'ANSWERING', 'SUGGESTED', 'ANSWERED_BY_HUMAN', 'RESOLVED', 'SKIPPED', 'FAILED'))
);
-- Answer worker claim: WHERE state IN ('DETECTED','ANSWERING') AND due_at <= now() ORDER BY due_at.
CREATE INDEX idx_questions_due ON qa.questions (due_at) WHERE state IN ('DETECTED', 'ANSWERING');
-- Stats: WHERE community_id = $1 AND created_at BETWEEN $2 AND $3.
CREATE INDEX idx_questions_community_created ON qa.questions (community_id, created_at);

CREATE TABLE qa.suggestions (
    id              uuid PRIMARY KEY,
    message_id      uuid NOT NULL,
    community_id    uuid NOT NULL,
    channel_id      uuid NOT NULL,
    asker_id        uuid NOT NULL,
    mode            text NOT NULL,
    answer_md       text NOT NULL,
    confidence      numeric(3,2) NOT NULL,
    evidence        jsonb NOT NULL,
    card_ids        uuid[] NOT NULL DEFAULT '{}',
    bot_message_id  uuid,
    state           text NOT NULL,
    provider        text,
    model_id        text,
    prompt_version  text NOT NULL,
    input_tokens    integer,
    output_tokens   integer,
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now(),
    version         bigint NOT NULL DEFAULT 1,
    CONSTRAINT uq_suggestions_message_id UNIQUE (message_id),
    CONSTRAINT fk_suggestions_question FOREIGN KEY (message_id) REFERENCES qa.questions (message_id) ON DELETE CASCADE,
    CONSTRAINT chk_suggestions_mode CHECK (mode IN ('SUGGEST', 'PUBLIC_REPLY')),
    CONSTRAINT chk_suggestions_state CHECK (state IN ('DELIVERED', 'PROMOTED', 'RETRACTED'))
);
-- Stats: WHERE community_id = $1 AND created_at BETWEEN $2 AND $3.
CREATE INDEX idx_suggestions_community_created ON qa.suggestions (community_id, created_at);
-- The asker's private cards after a page reload:
-- WHERE asker_id = $1 AND channel_id = $2 AND created_at > $3 AND state = 'DELIVERED'
--   AND bot_message_id IS NULL ORDER BY created_at DESC LIMIT $4.
CREATE INDEX idx_suggestions_asker_channel_created
    ON qa.suggestions (asker_id, channel_id, created_at DESC)
    WHERE state = 'DELIVERED' AND bot_message_id IS NULL;

CREATE TABLE qa.feedback (
    suggestion_id  uuid NOT NULL,
    user_id        uuid NOT NULL,
    verdict        text NOT NULL,
    created_at     timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT pk_feedback PRIMARY KEY (suggestion_id, user_id),
    CONSTRAINT fk_feedback_suggestion FOREIGN KEY (suggestion_id) REFERENCES qa.suggestions (id) ON DELETE CASCADE,
    CONSTRAINT chk_feedback_verdict CHECK (verdict IN ('HELPFUL', 'NOT_HELPFUL', 'WRONG'))
);

CREATE TABLE qa.knowledge_cards (
    id                  uuid PRIMARY KEY,
    community_id        uuid NOT NULL,
    channel_id          uuid NOT NULL,
    title               varchar(200) NOT NULL,
    question_canonical  text NOT NULL,
    answer_md           text NOT NULL,
    tags                text[] NOT NULL DEFAULT '{}',
    source_message_ids  uuid[] NOT NULL,
    status              text NOT NULL,
    confidence          numeric(3,2),
    origin              text NOT NULL,
    revision            integer NOT NULL DEFAULT 1,
    created_at          timestamptz NOT NULL DEFAULT now(),
    updated_at          timestamptz NOT NULL DEFAULT now(),
    version             bigint NOT NULL DEFAULT 1,
    CONSTRAINT chk_knowledge_cards_status CHECK (status IN ('DRAFT', 'PUBLISHED', 'NEEDS_REVIEW', 'STALE', 'ARCHIVED')),
    CONSTRAINT chk_knowledge_cards_origin CHECK (origin IN ('AI', 'MODERATOR'))
);
-- Library: WHERE community_id = $1 [AND status = $2] ORDER BY updated_at DESC, id DESC (keyset).
CREATE INDEX idx_knowledge_cards_community_status ON qa.knowledge_cards (community_id, status, updated_at DESC, id DESC);
CREATE INDEX idx_knowledge_cards_community_updated ON qa.knowledge_cards (community_id, updated_at DESC, id DESC);
-- Invalidation: WHERE source_message_ids && $1 (edited/deleted source message).
CREATE INDEX idx_knowledge_cards_sources ON qa.knowledge_cards USING gin (source_message_ids);

-- Curator queue: one row per resolved question waiting for card extraction.
CREATE TABLE qa.curation_jobs (
    message_id    uuid PRIMARY KEY,
    community_id  uuid NOT NULL,
    channel_id    uuid NOT NULL,
    answer_ids    uuid[] NOT NULL DEFAULT '{}',
    state         text NOT NULL DEFAULT 'PENDING',
    attempts      smallint NOT NULL DEFAULT 0,
    lease_until   timestamptz,
    card_id       uuid,
    last_error    text,
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT chk_curation_jobs_state CHECK (state IN ('PENDING', 'DONE', 'FAILED'))
);
-- Curator claim: WHERE state = 'PENDING' ORDER BY created_at FOR UPDATE SKIP LOCKED.
CREATE INDEX idx_curation_jobs_pending ON qa.curation_jobs (created_at) WHERE state = 'PENDING';

-- +goose Down
DROP TABLE IF EXISTS qa.curation_jobs;
DROP TABLE IF EXISTS qa.knowledge_cards;
DROP TABLE IF EXISTS qa.feedback;
DROP TABLE IF EXISTS qa.suggestions;
DROP TABLE IF EXISTS qa.questions;
DROP TABLE IF EXISTS qa.channel_cursors;
DROP TABLE IF EXISTS qa.channel_configs;
