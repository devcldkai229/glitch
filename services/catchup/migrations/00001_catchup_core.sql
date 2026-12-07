-- +goose Up
-- Catch-up (AI-5) without GLITCH Radio: shared segment summaries, personal
-- digests, daily digest runs, settings, feedback and an outbox for
-- catchup.digest_ready. Cross-context references are plain IDs.

-- One channel x one fixed 50-seq segment, shared by every reader (AI-5 §1).
CREATE TABLE catchup.segment_summaries (
    channel_id      uuid        NOT NULL,
    segment_no      bigint      NOT NULL,
    prompt_version  text        NOT NULL,
    community_id    uuid        NOT NULL,
    seq_from        bigint      NOT NULL,
    seq_to          bigint      NOT NULL,
    is_closed       boolean     NOT NULL,
    summary         jsonb       NOT NULL,
    meta            jsonb       NOT NULL,
    source_hash     bytea       NOT NULL,
    model_id        text,
    created_at      timestamptz NOT NULL DEFAULT now(),
    expires_at      timestamptz NOT NULL,
    CONSTRAINT pk_segment_summaries PRIMARY KEY (channel_id, segment_no, prompt_version),
    CONSTRAINT chk_segment_summaries_seq CHECK (seq_from >= 1 AND seq_to >= seq_from)
);
-- Janitor: DELETE ... WHERE expires_at < now().
CREATE INDEX idx_segment_summaries_expires ON catchup.segment_summaries (expires_at);
-- Purge when a community turns AI off: DELETE ... WHERE community_id = $1.
CREATE INDEX idx_segment_summaries_community ON catchup.segment_summaries (community_id);

CREATE TABLE catchup.digests (
    id              uuid        PRIMARY KEY,
    user_id         uuid        NOT NULL,
    community_id    uuid        NOT NULL,
    kind            text        NOT NULL,
    ranges_hash     bytea       NOT NULL,
    payload         jsonb       NOT NULL,
    model_id        text,
    prompt_version  text        NOT NULL,
    input_tokens    integer,
    output_tokens   integer,
    created_at      timestamptz NOT NULL DEFAULT now(),
    expires_at      timestamptz NOT NULL,
    CONSTRAINT chk_digests_kind CHECK (kind IN ('ON_DEMAND', 'DAILY')),
    -- Cache key: the same unread ranges give the same digest.
    CONSTRAINT uq_digests_scope UNIQUE (user_id, community_id, kind, ranges_hash)
);
CREATE INDEX idx_digests_expires ON catchup.digests (expires_at);
CREATE INDEX idx_digests_community ON catchup.digests (community_id);

CREATE TABLE catchup.user_settings (
    user_id              uuid        PRIMARY KEY,
    daily_enabled        boolean     NOT NULL DEFAULT false,
    delivery_local_time  time        NOT NULL DEFAULT '07:30',
    timezone             text        NOT NULL DEFAULT 'Asia/Ho_Chi_Minh',
    language             text        NOT NULL DEFAULT 'vi',
    last_opened_at       timestamptz,
    created_at           timestamptz NOT NULL DEFAULT now(),
    updated_at           timestamptz NOT NULL DEFAULT now(),
    version              bigint      NOT NULL DEFAULT 1,
    CONSTRAINT chk_user_settings_language CHECK (language IN ('vi', 'en')),
    -- The 15-minute delivery window never wraps past midnight.
    CONSTRAINT chk_user_settings_time CHECK (delivery_local_time <= '23:45')
);
-- Scheduler: WHERE daily_enabled (a small share of users).
CREATE INDEX idx_user_settings_daily ON catchup.user_settings (user_id) WHERE daily_enabled;

-- Communities a user opened catch-up or the overview for (Community has no
-- "communities of a user" RPC; the web sends them).
CREATE TABLE catchup.user_communities (
    user_id         uuid        NOT NULL,
    community_id    uuid        NOT NULL,
    last_opened_at  timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT pk_user_communities PRIMARY KEY (user_id, community_id)
);
-- Warmer: SELECT DISTINCT community_id ... WHERE last_opened_at > now() - 7 days.
CREATE INDEX idx_user_communities_recent ON catchup.user_communities (last_opened_at, community_id);

CREATE TABLE catchup.daily_runs (
    user_id      uuid        NOT NULL,
    local_date   date        NOT NULL,
    state        text        NOT NULL,
    digest_ids   uuid[]      NOT NULL DEFAULT '{}',
    attempts     smallint    NOT NULL DEFAULT 0,
    lease_until  timestamptz,
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT pk_daily_runs PRIMARY KEY (user_id, local_date),
    CONSTRAINT chk_daily_runs_state CHECK (state IN ('PENDING', 'DONE', 'SKIPPED', 'FAILED'))
);
-- Worker claim: WHERE state = 'PENDING' ORDER BY created_at ... SKIP LOCKED.
CREATE INDEX idx_daily_runs_pending ON catchup.daily_runs (created_at) WHERE state = 'PENDING';

CREATE TABLE catchup.digest_feedback (
    digest_id   uuid        NOT NULL,
    user_id     uuid        NOT NULL,
    rating      smallint    NOT NULL,
    reason      text,
    created_at  timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT pk_digest_feedback PRIMARY KEY (digest_id, user_id),
    CONSTRAINT fk_digest_feedback_digest FOREIGN KEY (digest_id) REFERENCES catchup.digests (id) ON DELETE CASCADE,
    CONSTRAINT chk_digest_feedback_rating CHECK (rating IN (-1, 1)),
    CONSTRAINT chk_digest_feedback_reason CHECK (
        reason IS NULL OR reason IN ('INACCURATE', 'MISSED_IMPORTANT', 'TOO_LONG', 'NOT_USEFUL')
    )
);

-- Transactional outbox (relayed to SNS by the worker).
CREATE TABLE catchup.outbox (
    id              uuid        PRIMARY KEY,
    event_type      text        NOT NULL,
    community_id    uuid        NOT NULL,
    payload         jsonb       NOT NULL,
    traceparent     text,
    created_at      timestamptz NOT NULL DEFAULT now(),
    published_at    timestamptz,
    attempts        integer     NOT NULL DEFAULT 0,
    next_attempt_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX idx_catchup_outbox_pending ON catchup.outbox (next_attempt_at) WHERE published_at IS NULL;

-- +goose Down
DROP TABLE IF EXISTS catchup.outbox;
DROP TABLE IF EXISTS catchup.digest_feedback;
DROP TABLE IF EXISTS catchup.daily_runs;
DROP TABLE IF EXISTS catchup.user_communities;
DROP TABLE IF EXISTS catchup.user_settings;
DROP TABLE IF EXISTS catchup.digests;
DROP TABLE IF EXISTS catchup.segment_summaries;
