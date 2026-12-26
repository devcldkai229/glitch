-- +goose Up
-- Lens (AI-9, GL-ADR-066): per-channel knowledge from attachments, GitHub
-- repos and public URLs. Cross-context references (channel, community, user,
-- asset) are plain IDs; Community stays the ACL authority and Messaging owns
-- the files. No token, secret or raw question text is stored here.

-- One row per channel that ever saw Lens settings. Lens is off by default.
CREATE TABLE lens.channel_settings (
    channel_id          uuid        PRIMARY KEY,
    community_id        uuid        NOT NULL,
    lens_enabled        boolean     NOT NULL DEFAULT false,
    -- Q4: private evidence may go to a cloud model only with this separate grant.
    cloud_for_private   boolean     NOT NULL DEFAULT false,
    consent_version     text        NOT NULL,
    enabled_by          uuid,
    enabled_at          timestamptz,
    -- Attachment discovery cursor (Messaging channel seq already scanned).
    attachments_after_seq bigint    NOT NULL DEFAULT 0,
    attachments_scan_at timestamptz NOT NULL DEFAULT now(),
    created_at          timestamptz NOT NULL DEFAULT now(),
    updated_at          timestamptz NOT NULL DEFAULT now(),
    version             bigint      NOT NULL DEFAULT 1,
    CONSTRAINT chk_channel_settings_seq CHECK (attachments_after_seq >= 0)
);
-- Discovery: SELECT ... WHERE lens_enabled ORDER BY attachments_scan_at LIMIT n.
CREATE INDEX idx_channel_settings_scan ON lens.channel_settings (attachments_scan_at) WHERE lens_enabled;
-- AI turned off for a community: UPDATE ... WHERE community_id = $1.
CREATE INDEX idx_channel_settings_community ON lens.channel_settings (community_id);

-- GitHub App installations seen through user authorization (C1).
CREATE TABLE lens.github_installations (
    installation_id bigint      PRIMARY KEY,
    account_login   text        NOT NULL,
    created_by      uuid        NOT NULL,
    suspended_at    timestamptz,
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now(),
    version         bigint      NOT NULL DEFAULT 1
);

-- A source is what a channel reads from: one attachment, one GitHub binding
-- (repo + branch + globs) or one public URL. Bindings in the API are sources
-- of kind GITHUB or URL.
CREATE TABLE lens.sources (
    id               uuid        PRIMARY KEY,
    channel_id       uuid        NOT NULL,
    community_id     uuid        NOT NULL,
    kind             text        NOT NULL,
    -- asset id | "<repo_id>@<branch>" | normalized URL; unique per channel.
    ref              text        NOT NULL,
    title            text        NOT NULL,
    state            text        NOT NULL DEFAULT 'PENDING',
    sensitivity      text        NOT NULL,
    granted_by       uuid,
    installation_id  bigint,
    repo_id          bigint,
    repo_private     boolean,
    branch           text,
    path_globs       text[]      NOT NULL DEFAULT '{}',
    url              text,
    last_synced_ref  text,
    last_synced_at   timestamptz,
    etag             text,
    error_code       text,
    next_sync_at     timestamptz,
    -- Set when serving stopped (Q3); the purge must finish within 5 minutes.
    removed_at       timestamptz,
    remove_reason    text,
    created_at       timestamptz NOT NULL DEFAULT now(),
    updated_at       timestamptz NOT NULL DEFAULT now(),
    version          bigint      NOT NULL DEFAULT 1,
    CONSTRAINT uq_sources_channel_kind_ref UNIQUE (channel_id, kind, ref),
    CONSTRAINT chk_sources_kind CHECK (kind IN ('ATTACHMENT', 'GITHUB', 'URL')),
    CONSTRAINT chk_sources_state CHECK (
        state IN ('PENDING', 'ACTIVE', 'SYNCING', 'DEFERRED', 'PAUSED', 'ERROR', 'REVOKED', 'REMOVING')
    ),
    CONSTRAINT chk_sources_sensitivity CHECK (sensitivity IN ('PUBLIC', 'PRIVATE')),
    CONSTRAINT chk_sources_remove_reason CHECK (
        remove_reason IS NULL OR remove_reason IN ('UNBOUND', 'LENS_DISABLED', 'AI_DISABLED', 'REVOKED', 'ASSET_DELETED')
    ),
    CONSTRAINT chk_sources_github CHECK (
        kind <> 'GITHUB' OR (installation_id IS NOT NULL AND repo_id IS NOT NULL AND branch IS NOT NULL)
    ),
    CONSTRAINT chk_sources_url CHECK (kind <> 'URL' OR url IS NOT NULL),
    CONSTRAINT chk_sources_globs CHECK (cardinality(path_globs) <= 10)
);
-- Listing a channel (#3, keyset on id) and the serving check (active ids):
-- uq_sources_channel_kind_ref leads with channel_id but orders by kind, so
-- the page walk needs its own index.
CREATE INDEX idx_sources_channel_id ON lens.sources (channel_id, id);
-- Purge worker: oldest REMOVING first.
CREATE INDEX idx_sources_removing ON lens.sources (removed_at) WHERE state = 'REMOVING';
-- Due work: GitHub/URL sync, and the periodic recheck that an attachment
-- still exists (deleted file or message => purge). One walk per kind.
CREATE INDEX idx_sources_due ON lens.sources (kind, next_sync_at)
    WHERE state IN ('ACTIVE', 'PENDING', 'DEFERRED', 'ERROR');

-- Versioned, immutable extraction of one file of a source (R3). A new commit
-- or a new file content makes a new row; the previous one becomes SUPERSEDED.
CREATE TABLE lens.artifacts (
    id               uuid        PRIMARY KEY,
    source_id        uuid        NOT NULL REFERENCES lens.sources (id) ON DELETE CASCADE,
    channel_id       uuid        NOT NULL,
    community_id     uuid        NOT NULL,
    -- File inside the source: "" for an attachment or URL, the path for GitHub.
    path             text        NOT NULL DEFAULT '',
    artifact_version integer     NOT NULL,
    content_sha256   bytea       NOT NULL,
    parser           text        NOT NULL,
    commit_sha       text,
    title            text        NOT NULL,
    sensitivity      text        NOT NULL,
    state            text        NOT NULL DEFAULT 'ACTIVE',
    chunk_count      integer     NOT NULL DEFAULT 0,
    created_at       timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT uq_artifacts_source_path_version UNIQUE (source_id, path, artifact_version),
    CONSTRAINT chk_artifacts_state CHECK (state IN ('ACTIVE', 'SUPERSEDED', 'DELETED')),
    CONSTRAINT chk_artifacts_sensitivity CHECK (sensitivity IN ('PUBLIC', 'PRIVATE')),
    CONSTRAINT chk_artifacts_version CHECK (artifact_version >= 1)
);
-- At most one ACTIVE version per file; the sync worker looks it up by path.
CREATE UNIQUE INDEX uq_artifacts_active_path ON lens.artifacts (source_id, path) WHERE state = 'ACTIVE';

CREATE TABLE lens.artifact_chunks (
    artifact_id uuid    NOT NULL REFERENCES lens.artifacts (id) ON DELETE CASCADE,
    ordinal     integer NOT NULL,
    anchor      text    NOT NULL,
    text        text    NOT NULL,
    CONSTRAINT pk_artifact_chunks PRIMARY KEY (artifact_id, ordinal),
    CONSTRAINT chk_artifact_chunks_text CHECK (octet_length(text) <= 4096),
    CONSTRAINT chk_artifact_chunks_ordinal CHECK (ordinal >= 0)
);

-- Parse and sync work, leased with SKIP LOCKED. error_code is normalized and
-- never carries file content.
CREATE TABLE lens.jobs (
    id            uuid        PRIMARY KEY,
    kind          text        NOT NULL,
    source_id     uuid        NOT NULL REFERENCES lens.sources (id) ON DELETE CASCADE,
    community_id  uuid        NOT NULL,
    dedupe_key    text        NOT NULL,
    payload       jsonb       NOT NULL DEFAULT '{}',
    state         text        NOT NULL DEFAULT 'PENDING',
    attempts      integer     NOT NULL DEFAULT 0,
    run_after     timestamptz NOT NULL DEFAULT now(),
    lease_until   timestamptz,
    error_code    text,
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT chk_jobs_kind CHECK (kind IN ('PARSE', 'SYNC')),
    CONSTRAINT chk_jobs_state CHECK (state IN ('PENDING', 'DONE', 'FAILED', 'DEFERRED'))
);
-- One open job per (kind, dedupe_key): re-enqueueing the same file is a no-op.
CREATE UNIQUE INDEX uq_jobs_open ON lens.jobs (kind, dedupe_key) WHERE state IN ('PENDING', 'DEFERRED');
-- Lease: ORDER BY run_after for open jobs of one kind.
CREATE INDEX idx_jobs_due ON lens.jobs (kind, run_after) WHERE state IN ('PENDING', 'DEFERRED');
-- Janitor: finished jobs older than 7 days.
CREATE INDEX idx_jobs_finished ON lens.jobs (updated_at) WHERE state IN ('DONE', 'FAILED');

-- Quick Ask history (7 days, only the asker sees it). The question is kept
-- as a hash; the answer is needed to show the history and is purged with it.
CREATE TABLE lens.asks (
    id            uuid        PRIMARY KEY,
    user_id       uuid        NOT NULL,
    channel_id    uuid        NOT NULL,
    community_id  uuid        NOT NULL,
    question_hash bytea       NOT NULL,
    status        text        NOT NULL,
    model_scope   text        NOT NULL,
    answer        jsonb       NOT NULL,
    created_at    timestamptz NOT NULL DEFAULT now(),
    expires_at    timestamptz NOT NULL,
    CONSTRAINT chk_asks_status CHECK (status IN ('ANSWERED', 'INSUFFICIENT_EVIDENCE', 'REFUSED')),
    CONSTRAINT chk_asks_model_scope CHECK (model_scope IN ('none', 'cloud', 'local', 'cloud_private'))
);
CREATE INDEX idx_asks_expires ON lens.asks (expires_at);
-- Purge with the channel (Lens off): DELETE ... WHERE channel_id = $1.
CREATE INDEX idx_asks_channel ON lens.asks (channel_id);

CREATE TABLE lens.ask_feedback (
    ask_id      uuid        PRIMARY KEY REFERENCES lens.asks (id) ON DELETE CASCADE,
    user_id     uuid        NOT NULL,
    rating      smallint    NOT NULL,
    reason      text,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT chk_ask_feedback_rating CHECK (rating IN (-1, 1)),
    CONSTRAINT chk_ask_feedback_reason CHECK (
        reason IS NULL OR reason IN ('INACCURATE', 'MISSING_SOURCE', 'NOT_USEFUL', 'WRONG_CITATION')
    )
);

-- Transactional outbox (relayed to SNS by the worker): ids only, never text.
CREATE TABLE lens.outbox (
    id              uuid        PRIMARY KEY,
    event_type      text        NOT NULL,
    community_id    uuid        NOT NULL,
    channel_id      uuid        NOT NULL,
    payload         jsonb       NOT NULL,
    traceparent     text,
    created_at      timestamptz NOT NULL DEFAULT now(),
    published_at    timestamptz,
    attempts        integer     NOT NULL DEFAULT 0,
    next_attempt_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT chk_lens_outbox_type CHECK (event_type IN ('lens.artifact.ready', 'lens.source.removed'))
);
CREATE INDEX idx_lens_outbox_pending ON lens.outbox (next_attempt_at) WHERE published_at IS NULL;

-- +goose Down
DROP TABLE IF EXISTS lens.outbox;
DROP TABLE IF EXISTS lens.ask_feedback;
DROP TABLE IF EXISTS lens.asks;
DROP TABLE IF EXISTS lens.jobs;
DROP TABLE IF EXISTS lens.artifact_chunks;
DROP TABLE IF EXISTS lens.artifacts;
DROP TABLE IF EXISTS lens.sources;
DROP TABLE IF EXISTS lens.github_installations;
DROP TABLE IF EXISTS lens.channel_settings;
