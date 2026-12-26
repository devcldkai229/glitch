-- +goose Up
-- Discovery read models (GL-ADR-033). Fed by the discovery consumer from
-- domain events (message/thread/member) of PUBLIC, ACTIVE communities and
-- guest-visible channels only; never from scanning messages. No message body
-- and no user id is stored: distinct authors are a HyperLogLog sketch.
SET LOCAL lock_timeout = '5s';

-- Hourly activity per community (35-day retention, purged by the worker).
CREATE TABLE community.discovery_activity_hourly (
    community_id    uuid NOT NULL REFERENCES community.communities (id) ON DELETE CASCADE,
    bucket_hour     timestamptz NOT NULL,
    messages        integer NOT NULL DEFAULT 0,
    thread_replies  integer NOT NULL DEFAULT 0,
    threads_created integer NOT NULL DEFAULT 0,
    attachments     integer NOT NULL DEFAULT 0,
    joins           integer NOT NULL DEFAULT 0,
    leaves          integer NOT NULL DEFAULT 0,
    CONSTRAINT pk_discovery_activity_hourly PRIMARY KEY (community_id, bucket_hour)
);
-- Query: scorer window (bucket_hour >= now()-14d), purge (< now()-35d), Pulse rollup.
CREATE INDEX idx_discovery_activity_hourly_hour ON community.discovery_activity_hourly (bucket_hour);

-- Distinct authors per community and day: HyperLogLog registers (256 bytes,
-- p=8). Anonymous by construction (hashed register maxima, no ids).
CREATE TABLE community.discovery_authors_daily (
    community_id uuid NOT NULL REFERENCES community.communities (id) ON DELETE CASCADE,
    day          date NOT NULL,
    hll          bytea NOT NULL,
    CONSTRAINT pk_discovery_authors_daily PRIMARY KEY (community_id, day)
);

-- Scores, recomputed every 10 minutes for communities with recent activity.
CREATE TABLE community.discovery_scores (
    community_id     uuid PRIMARY KEY REFERENCES community.communities (id) ON DELETE CASCADE,
    activity_24h     double precision NOT NULL DEFAULT 0,
    activity_7d      double precision NOT NULL DEFAULT 0,
    activity_prev_7d double precision NOT NULL DEFAULT 0,
    messages_7d      integer NOT NULL DEFAULT 0,
    authors_7d       integer NOT NULL DEFAULT 0,
    joins_7d         integer NOT NULL DEFAULT 0,
    trending_score   double precision NOT NULL DEFAULT 0,
    rising_score     double precision NOT NULL DEFAULT 0,
    gem_score        double precision NOT NULL DEFAULT 0,
    eligible         boolean NOT NULL DEFAULT false,
    computed_at      timestamptz NOT NULL DEFAULT now()
);
-- Query: ORDER BY <score> DESC LIMIT n over eligible communities (one per sort).
CREATE INDEX idx_discovery_scores_trending ON community.discovery_scores (trending_score DESC, community_id) WHERE eligible;
CREATE INDEX idx_discovery_scores_rising ON community.discovery_scores (rising_score DESC, community_id) WHERE eligible AND rising_score > 0;
CREATE INDEX idx_discovery_scores_gem ON community.discovery_scores (gem_score DESC, community_id) WHERE eligible AND gem_score > 0;

-- Platform pulse per topic and hour (sum over communities tagged with it).
CREATE TABLE community.discovery_topic_hourly (
    topic_key          text NOT NULL,
    bucket_hour        timestamptz NOT NULL,
    activity           double precision NOT NULL DEFAULT 0,
    active_communities integer NOT NULL DEFAULT 0,
    CONSTRAINT pk_discovery_topic_hourly PRIMARY KEY (topic_key, bucket_hour)
);
CREATE INDEX idx_discovery_topic_hourly_hour ON community.discovery_topic_hourly (bucket_hour);

-- Public threads (guest-visible, non-NSFW channels only): title + counts,
-- never message content. Owner decision 2026-11-28.
CREATE TABLE community.discovery_threads (
    thread_id          uuid PRIMARY KEY,
    community_id       uuid NOT NULL REFERENCES community.communities (id) ON DELETE CASCADE,
    channel_id         uuid NOT NULL,
    root_message_id    uuid,
    created_by_user_id uuid,
    name               text NOT NULL,
    reply_count        integer NOT NULL DEFAULT 0,
    created_at         timestamptz NOT NULL,
    last_activity_at   timestamptz NOT NULL
);
-- Query: trending discussions (ORDER BY last_activity_at DESC / reply_count) per community or globally.
CREATE INDEX idx_discovery_threads_activity ON community.discovery_threads (last_activity_at DESC);
CREATE INDEX idx_discovery_threads_community ON community.discovery_threads (community_id, last_activity_at DESC);
-- Query: message.author_purged removes the purged author's threads.
CREATE INDEX idx_discovery_threads_author ON community.discovery_threads (created_by_user_id);

-- +goose Down
DROP TABLE IF EXISTS community.discovery_threads;
DROP TABLE IF EXISTS community.discovery_topic_hourly;
DROP TABLE IF EXISTS community.discovery_scores;
DROP TABLE IF EXISTS community.discovery_authors_daily;
DROP TABLE IF EXISTS community.discovery_activity_hourly;
