-- +goose Up
-- AI moderation (AI-1, GL-ADR-070). Community owns who may change the
-- settings; Messaging owns the messages, the report queue and hiding. This
-- schema holds what a community asked for and what the cascade found.
-- Message text is never stored here.
CREATE TABLE moderation.community_settings (
    community_id    uuid PRIMARY KEY,
    mode            text NOT NULL DEFAULT 'OFF',
    categories      text[] NOT NULL DEFAULT ARRAY['spam', 'insult', 'harassment', 'threat'],
    blocked_words   text[] NOT NULL DEFAULT '{}',
    blocked_domains text[] NOT NULL DEFAULT '{}',
    updated_by      uuid NOT NULL,
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now(),
    version         bigint NOT NULL DEFAULT 1,
    CONSTRAINT chk_community_settings_mode CHECK (mode IN ('OFF', 'FLAG', 'AUTO_HIDE')),
    CONSTRAINT chk_community_settings_categories CHECK (categories <@ ARRAY['spam', 'insult', 'harassment', 'threat']),
    CONSTRAINT chk_community_settings_words CHECK (cardinality(blocked_words) <= 200),
    CONSTRAINT chk_community_settings_domains CHECK (cardinality(blocked_domains) <= 200)
);

-- One finding per message text (content_revision). Append-only except for the
-- people's verdict (outcome), which measures how often the cascade is right.
CREATE TABLE moderation.findings (
    id               uuid PRIMARY KEY,
    community_id     uuid NOT NULL,
    channel_id       uuid NOT NULL,
    message_id       uuid NOT NULL,
    content_revision bigint NOT NULL,
    author_id        uuid,
    stage            text NOT NULL,
    category         text NOT NULL,
    score            real NOT NULL,
    action           text NOT NULL,
    model            text,
    outcome          text,
    outcome_at       timestamptz,
    created_at       timestamptz NOT NULL DEFAULT now(),
    purge_after      timestamptz NOT NULL DEFAULT now() + interval '90 days',
    CONSTRAINT uq_findings_message UNIQUE (message_id, content_revision),
    CONSTRAINT chk_findings_stage CHECK (stage IN ('RULE', 'CLASSIFIER', 'MODEL')),
    CONSTRAINT chk_findings_action CHECK (action IN ('FLAG', 'HIDE')),
    CONSTRAINT chk_findings_score CHECK (score BETWEEN 0 AND 1),
    CONSTRAINT chk_findings_outcome CHECK (outcome IS NULL OR outcome IN ('UPHELD', 'OVERTURNED')),
    CONSTRAINT chk_findings_outcome_at CHECK ((outcome IS NULL) = (outcome_at IS NULL))
);
-- The settings page: WHERE community_id = $1 AND (created_at, id) < (…) ORDER BY created_at DESC, id DESC,
-- and its 30-day summary (WHERE community_id = $1 AND created_at > …).
CREATE INDEX idx_findings_community ON moderation.findings (community_id, created_at DESC, id DESC);
-- Erasure of an author, and the hourly purge.
CREATE INDEX idx_findings_author ON moderation.findings (author_id) WHERE author_id IS NOT NULL;
CREATE INDEX idx_findings_purge ON moderation.findings (purge_after);

-- +goose Down
DROP TABLE IF EXISTS moderation.findings;
DROP TABLE IF EXISTS moderation.community_settings;
