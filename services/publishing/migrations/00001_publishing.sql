-- +goose Up
-- Publishing (GL-ADR-038): Glints and everything that hangs off one Glint.
-- Publishing is the only authority for Glint content, its media pipeline,
-- placements (pin / feature), reactions, bookmarks, polls and comments
-- (Messaging threads are channel-bound, so comments live here, one writer).
-- Cross-context ids (users, communities, channels, topics) are stable ids
-- without FKs; Community and Identity are asked at write and at read.

CREATE TABLE publishing.glints (
    id                uuid PRIMARY KEY,
    author_user_id    uuid NOT NULL,
    origin_type       text NOT NULL,
    community_id      uuid,
    channel_id        uuid,
    format            text NOT NULL,
    title             text,
    caption           text NOT NULL DEFAULT '',
    audience          text NOT NULL,
    discoverable      boolean NOT NULL DEFAULT false,
    allow_relay       boolean NOT NULL DEFAULT false,
    allow_comments    boolean NOT NULL DEFAULT true,
    state             text NOT NULL,
    moderation_state  text NOT NULL DEFAULT 'NONE',
    scheduled_at      timestamptz,
    published_at      timestamptz,
    expires_at        timestamptz,
    removed_at        timestamptz,
    source_revision   integer NOT NULL DEFAULT 1,
    -- Snapshot counters for cards; the rollups table is the truth. Moved by
    -- the interaction writes in their own transaction (one row per Glint).
    reaction_count    bigint NOT NULL DEFAULT 0,
    comment_count     bigint NOT NULL DEFAULT 0,
    -- Synthetic corpus rows (WorldSeed perf data) are never real users' content.
    synthetic         boolean NOT NULL DEFAULT false,
    created_at        timestamptz NOT NULL DEFAULT now(),
    updated_at        timestamptz NOT NULL DEFAULT now(),
    version           bigint NOT NULL DEFAULT 1,
    CONSTRAINT chk_glints_origin_type CHECK (origin_type IN ('PERSONAL', 'COMMUNITY', 'CHANNEL')),
    CONSTRAINT chk_glints_scope CHECK (
        (origin_type = 'PERSONAL'  AND community_id IS NULL     AND channel_id IS NULL) OR
        (origin_type = 'COMMUNITY' AND community_id IS NOT NULL AND channel_id IS NULL) OR
        (origin_type = 'CHANNEL'   AND community_id IS NOT NULL AND channel_id IS NOT NULL)),
    CONSTRAINT chk_glints_format CHECK (format IN ('TEXT', 'PHOTO', 'GALLERY', 'VIDEO', 'AUDIO', 'POLL')),
    CONSTRAINT chk_glints_audience CHECK (
        (origin_type = 'PERSONAL'  AND audience IN ('ONLY_ME', 'FOLLOWERS', 'FRIENDS', 'PUBLIC')) OR
        (origin_type = 'COMMUNITY' AND audience IN ('MEMBERS', 'PUBLIC')) OR
        (origin_type = 'CHANNEL'   AND audience = 'CHANNEL')),
    CONSTRAINT chk_glints_state CHECK (state IN ('DRAFT', 'PROCESSING', 'FAILED_PROCESSING', 'REVIEW_PENDING',
        'PUBLISHED', 'ARCHIVED', 'REMOVED', 'EXPIRED', 'DELETED')),
    CONSTRAINT chk_glints_moderation_state CHECK (moderation_state IN ('NONE', 'PENDING', 'APPROVED', 'LIMITED', 'REMOVED')),
    CONSTRAINT chk_glints_published_at CHECK (state <> 'PUBLISHED' OR published_at IS NOT NULL),
    CONSTRAINT chk_glints_caption_len CHECK (char_length(caption) <= 4000),
    CONSTRAINT chk_glints_title_len CHECK (title IS NULL OR char_length(title) <= 200),
    CONSTRAINT chk_glints_expiry CHECK (expires_at IS NULL OR published_at IS NULL OR expires_at > published_at),
    CONSTRAINT chk_glints_counts CHECK (reaction_count >= 0 AND comment_count >= 0)
);

-- Surface lists (design §2.1): each is a keyset on (published_at DESC, id DESC)
-- over PUBLISHED rows of one origin, so the partial index predicate matches
-- the list query exactly.
CREATE INDEX idx_glints_personal_published ON publishing.glints (author_user_id, published_at DESC, id DESC)
    WHERE state = 'PUBLISHED' AND origin_type = 'PERSONAL';
CREATE INDEX idx_glints_community_published ON publishing.glints (community_id, published_at DESC, id DESC)
    WHERE state = 'PUBLISHED' AND origin_type = 'COMMUNITY';
CREATE INDEX idx_glints_channel_published ON publishing.glints (channel_id, published_at DESC, id DESC)
    WHERE state = 'PUBLISHED' AND origin_type = 'CHANNEL';
-- Author's studio: own drafts and everything else, newest edit first.
CREATE INDEX idx_glints_author_updated ON publishing.glints (author_user_id, updated_at DESC, id DESC);
-- Flow / Discover candidates: discoverable public Glints, newest first.
CREATE INDEX idx_glints_discoverable ON publishing.glints (published_at DESC, id DESC)
    WHERE state = 'PUBLISHED' AND discoverable;
-- Signals expiry sweep (published rows with an expiry).
CREATE INDEX idx_glints_expiring ON publishing.glints (expires_at, id)
    WHERE state = 'PUBLISHED' AND expires_at IS NOT NULL;
-- Scheduled publish sweep.
CREATE INDEX idx_glints_scheduled ON publishing.glints (scheduled_at, id)
    WHERE scheduled_at IS NOT NULL AND state IN ('DRAFT', 'PROCESSING', 'REVIEW_PENDING');

-- Uploaded source files. Bytes live in S3 (LocalStack): quarantine key until
-- scanned, then renditions in the assets bucket. Keys are server-generated.
CREATE TABLE publishing.media_assets (
    id                uuid PRIMARY KEY,
    owner_user_id     uuid NOT NULL,
    kind              text NOT NULL,
    state             text NOT NULL,
    source_revision   integer NOT NULL DEFAULT 1,
    content_type      text NOT NULL,
    size_bytes        bigint NOT NULL,
    checksum_sha256   text,
    quarantine_key    text NOT NULL,
    width             integer,
    height            integer,
    duration_ms       integer,
    poster_key        text,
    failure_code      text,
    synthetic         boolean NOT NULL DEFAULT false,
    created_at        timestamptz NOT NULL DEFAULT now(),
    updated_at        timestamptz NOT NULL DEFAULT now(),
    version           bigint NOT NULL DEFAULT 1,
    CONSTRAINT chk_media_assets_kind CHECK (kind IN ('IMAGE', 'VIDEO', 'AUDIO')),
    CONSTRAINT chk_media_assets_state CHECK (state IN ('PENDING_UPLOAD', 'UPLOADED', 'SCANNING', 'PROCESSING',
        'READY', 'FAILED', 'REJECTED', 'DELETED')),
    CONSTRAINT chk_media_assets_size CHECK (size_bytes > 0),
    CONSTRAINT uq_media_assets_quarantine_key UNIQUE (quarantine_key)
);
-- "My recent uploads" and the orphan sweep (old PENDING_UPLOAD rows of one owner).
CREATE INDEX idx_media_assets_owner ON publishing.media_assets (owner_user_id, created_at DESC, id DESC);
CREATE INDEX idx_media_assets_stale_pending ON publishing.media_assets (created_at, id)
    WHERE state = 'PENDING_UPLOAD';

CREATE TABLE publishing.media_renditions (
    id               uuid PRIMARY KEY,
    asset_id         uuid NOT NULL REFERENCES publishing.media_assets (id),
    source_revision  integer NOT NULL,
    profile_key      text NOT NULL,
    codec            text NOT NULL,
    width            integer,
    height           integer,
    duration_ms      integer,
    bitrate          integer,
    object_key       text NOT NULL,
    content_type     text NOT NULL,
    size_bytes       bigint,
    checksum_sha256  text,
    state            text NOT NULL,
    created_at       timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT chk_media_renditions_state CHECK (state IN ('READY', 'FAILED')),
    CONSTRAINT uq_media_renditions_profile UNIQUE (asset_id, source_revision, profile_key)
);

-- Work queue: scan, probe, transcode, poster, waveform. Leased with a fence
-- so a slow worker whose lease expired can never commit over a newer one.
CREATE TABLE publishing.media_processing_jobs (
    id               uuid PRIMARY KEY,
    asset_id         uuid NOT NULL REFERENCES publishing.media_assets (id),
    source_revision  integer NOT NULL,
    job_type         text NOT NULL,
    state            text NOT NULL,
    attempts         integer NOT NULL DEFAULT 0,
    next_attempt_at  timestamptz NOT NULL DEFAULT now(),
    lease_owner      text,
    lease_until      timestamptz,
    fence            bigint NOT NULL DEFAULT 0,
    failure_code     text,
    created_at       timestamptz NOT NULL DEFAULT now(),
    updated_at       timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT chk_media_processing_jobs_type CHECK (job_type IN ('SCAN', 'TRANSCODE')),
    CONSTRAINT chk_media_processing_jobs_state CHECK (state IN ('QUEUED', 'RUNNING', 'DONE', 'FAILED', 'DEAD')),
    CONSTRAINT uq_media_processing_jobs UNIQUE (asset_id, source_revision, job_type)
);
-- Worker claim: SELECT … WHERE state IN ('QUEUED','RUNNING') AND next_attempt_at <= now()
-- ORDER BY next_attempt_at, id FOR UPDATE SKIP LOCKED (RUNNING = expired lease retry).
CREATE INDEX idx_media_processing_jobs_due ON publishing.media_processing_jobs (next_attempt_at, id)
    WHERE state IN ('QUEUED', 'RUNNING');

CREATE TABLE publishing.glint_media (
    glint_id         uuid NOT NULL REFERENCES publishing.glints (id),
    position         smallint NOT NULL,
    asset_id         uuid NOT NULL REFERENCES publishing.media_assets (id),
    asset_revision   integer NOT NULL,
    alt_text         text,
    clip_start_ms    integer,
    clip_end_ms      integer,
    CONSTRAINT pk_glint_media PRIMARY KEY (glint_id, position),
    CONSTRAINT chk_glint_media_position CHECK (position BETWEEN 0 AND 19),
    CONSTRAINT chk_glint_media_alt_len CHECK (alt_text IS NULL OR char_length(alt_text) <= 1000),
    CONSTRAINT chk_glint_media_clip CHECK (clip_end_ms IS NULL OR clip_start_ms IS NULL OR clip_end_ms > clip_start_ms)
);
-- Asset -> Glints that use it (READY fan-out, deletion checks).
CREATE INDEX idx_glint_media_asset ON publishing.glint_media (asset_id);

CREATE TABLE publishing.glint_topics (
    glint_id   uuid NOT NULL REFERENCES publishing.glints (id),
    topic_key  text NOT NULL,
    CONSTRAINT pk_glint_topics PRIMARY KEY (glint_id, topic_key),
    CONSTRAINT chk_glint_topics_key CHECK (topic_key ~ '^[a-z0-9][a-z0-9_-]{0,63}$')
);
-- Topic shelf: Glints of one topic (joined back to glints for state/order).
CREATE INDEX idx_glint_topics_topic ON publishing.glint_topics (topic_key, glint_id);

-- Poll format: options and one vote per user per Glint.
CREATE TABLE publishing.glint_poll_options (
    glint_id    uuid NOT NULL REFERENCES publishing.glints (id),
    position    smallint NOT NULL,
    label       text NOT NULL,
    vote_count  bigint NOT NULL DEFAULT 0,
    CONSTRAINT pk_glint_poll_options PRIMARY KEY (glint_id, position),
    CONSTRAINT chk_glint_poll_options_position CHECK (position BETWEEN 0 AND 9),
    CONSTRAINT chk_glint_poll_options_label CHECK (char_length(label) BETWEEN 1 AND 120),
    CONSTRAINT chk_glint_poll_options_votes CHECK (vote_count >= 0)
);
CREATE TABLE publishing.glint_poll_votes (
    glint_id    uuid NOT NULL,
    user_id     uuid NOT NULL,
    position    smallint NOT NULL,
    created_at  timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT pk_glint_poll_votes PRIMARY KEY (glint_id, user_id),
    CONSTRAINT fk_glint_poll_votes_option FOREIGN KEY (glint_id, position)
        REFERENCES publishing.glint_poll_options (glint_id, position)
);

-- Pin / feature (design §3.2). One active placement per (surface, glint);
-- a placement never widens the source's audience (checked at read).
CREATE TABLE publishing.glint_placements (
    id            uuid PRIMARY KEY,
    glint_id      uuid NOT NULL REFERENCES publishing.glints (id),
    surface_type  text NOT NULL,
    surface_id    uuid NOT NULL,
    placed_by     uuid NOT NULL,
    rank          integer NOT NULL DEFAULT 0,
    state         text NOT NULL,
    reason        text,
    placed_at     timestamptz NOT NULL,
    expires_at    timestamptz,
    removed_at    timestamptz,
    removed_by    uuid,
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now(),
    version       bigint NOT NULL DEFAULT 1,
    CONSTRAINT chk_glint_placements_surface CHECK (surface_type IN ('COMMUNITY_FEATURED', 'CHANNEL_PINNED', 'PROFILE_PINNED')),
    CONSTRAINT chk_glint_placements_state CHECK (state IN ('ACTIVE', 'REMOVED', 'INVALIDATED'))
);
CREATE UNIQUE INDEX uq_glint_placements_active ON publishing.glint_placements (surface_type, surface_id, glint_id)
    WHERE state = 'ACTIVE';
-- Surface read: active placements of one surface by rank.
CREATE INDEX idx_glint_placements_surface ON publishing.glint_placements (surface_type, surface_id, rank, id)
    WHERE state = 'ACTIVE';
-- Source removed / permission revoked -> invalidate its placements.
CREATE INDEX idx_glint_placements_glint ON publishing.glint_placements (glint_id) WHERE state = 'ACTIVE';

-- One row per (surface) serialises the placement cap (10) without a count race.
CREATE TABLE publishing.placement_surfaces (
    surface_type  text NOT NULL,
    surface_id    uuid NOT NULL,
    active_count  integer NOT NULL DEFAULT 0,
    version       bigint NOT NULL DEFAULT 1,
    CONSTRAINT pk_placement_surfaces PRIMARY KEY (surface_type, surface_id),
    CONSTRAINT chk_placement_surfaces_count CHECK (active_count BETWEEN 0 AND 10)
);

CREATE TABLE publishing.glint_reactions (
    glint_id      uuid NOT NULL REFERENCES publishing.glints (id),
    user_id       uuid NOT NULL,
    reaction_key  text NOT NULL,
    created_at    timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT pk_glint_reactions PRIMARY KEY (glint_id, user_id, reaction_key),
    CONSTRAINT chk_glint_reactions_key CHECK (reaction_key ~ '^[a-z0-9_]{1,32}$')
);

CREATE TABLE publishing.glint_bookmarks (
    user_id     uuid NOT NULL,
    glint_id    uuid NOT NULL REFERENCES publishing.glints (id),
    created_at  timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT pk_glint_bookmarks PRIMARY KEY (user_id, glint_id)
);
-- "My bookmarks", newest first.
CREATE INDEX idx_glint_bookmarks_user ON publishing.glint_bookmarks (user_id, created_at DESC, glint_id DESC);

-- Comments: depth ≤ 2 (a reply to a top-level comment). The composite FK
-- keeps a reply on the same Glint as its parent.
CREATE TABLE publishing.glint_comments (
    id              uuid PRIMARY KEY,
    glint_id        uuid NOT NULL REFERENCES publishing.glints (id),
    author_user_id  uuid NOT NULL,
    parent_id       uuid,
    depth           smallint NOT NULL DEFAULT 0,
    body            text NOT NULL,
    state           text NOT NULL DEFAULT 'VISIBLE',
    reply_count     integer NOT NULL DEFAULT 0,
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now(),
    version         bigint NOT NULL DEFAULT 1,
    CONSTRAINT uq_glint_comments_glint_id UNIQUE (glint_id, id),
    CONSTRAINT fk_glint_comments_parent FOREIGN KEY (glint_id, parent_id)
        REFERENCES publishing.glint_comments (glint_id, id),
    CONSTRAINT chk_glint_comments_depth CHECK ((parent_id IS NULL) = (depth = 0) AND depth BETWEEN 0 AND 1),
    CONSTRAINT chk_glint_comments_state CHECK (state IN ('VISIBLE', 'DELETED', 'REMOVED')),
    CONSTRAINT chk_glint_comments_body CHECK (char_length(body) BETWEEN 1 AND 2000),
    CONSTRAINT chk_glint_comments_replies CHECK (reply_count >= 0)
);
-- Top-level comments of a Glint (oldest first, keyset) and replies of one comment.
CREATE INDEX idx_glint_comments_top ON publishing.glint_comments (glint_id, created_at, id) WHERE parent_id IS NULL;
CREATE INDEX idx_glint_comments_replies ON publishing.glint_comments (parent_id, created_at, id) WHERE parent_id IS NOT NULL;

-- Hourly aggregates written by the rollup job (views counted in Redis HLL,
-- never one row update per view).
CREATE TABLE publishing.glint_interaction_rollups (
    glint_id              uuid NOT NULL REFERENCES publishing.glints (id),
    bucket_start          timestamptz NOT NULL,
    view_count            bigint NOT NULL DEFAULT 0,
    unique_view_estimate  bigint NOT NULL DEFAULT 0,
    reaction_count        bigint NOT NULL DEFAULT 0,
    comment_count         bigint NOT NULL DEFAULT 0,
    revision              integer NOT NULL DEFAULT 1,
    CONSTRAINT pk_glint_interaction_rollups PRIMARY KEY (glint_id, bucket_start)
);

-- Viewer "Not interested" (GL-ADR-038 §controls): hides a Glint or an author
-- from that viewer's Flow / Home.
CREATE TABLE publishing.viewer_hides (
    user_id      uuid NOT NULL,
    target_type  text NOT NULL,
    target_id    uuid NOT NULL,
    created_at   timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT pk_viewer_hides PRIMARY KEY (user_id, target_type, target_id),
    CONSTRAINT chk_viewer_hides_type CHECK (target_type IN ('GLINT', 'AUTHOR'))
);

CREATE TABLE publishing.outbox_events (
    event_id          uuid PRIMARY KEY,
    aggregate_type    text NOT NULL,
    aggregate_id      uuid NOT NULL,
    aggregate_version bigint,
    event_type        text NOT NULL,
    schema_version    integer NOT NULL DEFAULT 1,
    occurred_at       timestamptz NOT NULL,
    created_at        timestamptz NOT NULL DEFAULT now(),
    payload           jsonb,
    published_at      timestamptz,
    attempts          integer NOT NULL DEFAULT 0,
    next_attempt_at   timestamptz,
    lease_owner       text,
    lease_until       timestamptz,
    failure_code      text
);
CREATE INDEX idx_publishing_outbox_due ON publishing.outbox_events (next_attempt_at, created_at)
    WHERE published_at IS NULL;

CREATE TABLE publishing.consumer_inbox (
    consumer_name     text NOT NULL,
    source_event_id   uuid NOT NULL,
    first_received_at timestamptz NOT NULL DEFAULT now(),
    processed_at      timestamptz,
    attempts          integer NOT NULL DEFAULT 0,
    state             text NOT NULL DEFAULT 'RECEIVED',
    CONSTRAINT pk_consumer_inbox PRIMARY KEY (consumer_name, source_event_id)
);

-- +goose Down
DROP TABLE IF EXISTS publishing.consumer_inbox;
DROP TABLE IF EXISTS publishing.outbox_events;
DROP TABLE IF EXISTS publishing.viewer_hides;
DROP TABLE IF EXISTS publishing.glint_interaction_rollups;
DROP TABLE IF EXISTS publishing.glint_comments;
DROP TABLE IF EXISTS publishing.glint_bookmarks;
DROP TABLE IF EXISTS publishing.glint_reactions;
DROP TABLE IF EXISTS publishing.placement_surfaces;
DROP TABLE IF EXISTS publishing.glint_placements;
DROP TABLE IF EXISTS publishing.glint_poll_votes;
DROP TABLE IF EXISTS publishing.glint_poll_options;
DROP TABLE IF EXISTS publishing.glint_topics;
DROP TABLE IF EXISTS publishing.glint_media;
DROP TABLE IF EXISTS publishing.media_processing_jobs;
DROP TABLE IF EXISTS publishing.media_renditions;
DROP TABLE IF EXISTS publishing.media_assets;
DROP TABLE IF EXISTS publishing.glints;
