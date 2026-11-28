-- +goose Up
-- Broadcast Control (GL-ADR-040): the control plane of GLITCH Live. It owns
-- the broadcast state machine, the encoder (LiveKit Egress) job per
-- generation, stage roles, recording consent and moderation. It never relays
-- video: the stage is a Media BROADCAST_STAGE session, viewers pull HLS from
-- the origin (MediaMTX), which asks this service to authorize each read.

CREATE TABLE broadcast.broadcasts (
    id                 uuid PRIMARY KEY,
    host_user_id       uuid NOT NULL,
    origin_type        text NOT NULL,
    community_id       uuid,
    channel_id         uuid,
    title              text NOT NULL,
    topic_key          text,
    orientation        text NOT NULL DEFAULT 'LANDSCAPE',
    audience           text NOT NULL,
    discoverable       boolean NOT NULL DEFAULT false,
    gifts_enabled      boolean NOT NULL DEFAULT true,
    chat_mode          text NOT NULL DEFAULT 'OPEN',
    slow_mode_seconds  integer NOT NULL DEFAULT 0,
    state              text NOT NULL,
    recording_policy   text NOT NULL DEFAULT 'OFF',
    -- Media Control session of the stage (an id, no FK across schemas).
    stage_session_id   uuid,
    -- Every (re)start of the encoder bumps generation; outputs and live
    -- events carry it so a stale encoder or event can be fenced off.
    generation         integer NOT NULL DEFAULT 0,
    -- Path on the origin: live/<stream_key>. Random, never the broadcast id,
    -- rotated per generation. Not a secret on its own (reads still need a grant).
    stream_key         text NOT NULL,
    started_at         timestamptz,
    live_at            timestamptz,
    ended_at           timestamptz,
    end_reason         text,
    replay_asset_id    uuid,
    moderation_state   text NOT NULL DEFAULT 'NONE',
    peak_viewers       integer NOT NULL DEFAULT 0,
    synthetic          boolean NOT NULL DEFAULT false,
    created_at         timestamptz NOT NULL DEFAULT now(),
    updated_at         timestamptz NOT NULL DEFAULT now(),
    version            bigint NOT NULL DEFAULT 1,
    CONSTRAINT chk_broadcasts_origin_type CHECK (origin_type IN ('PERSONAL', 'COMMUNITY', 'CHANNEL')),
    CONSTRAINT chk_broadcasts_scope CHECK (
        (origin_type = 'PERSONAL'  AND community_id IS NULL     AND channel_id IS NULL) OR
        (origin_type = 'COMMUNITY' AND community_id IS NOT NULL AND channel_id IS NULL) OR
        (origin_type = 'CHANNEL'   AND community_id IS NOT NULL AND channel_id IS NOT NULL)),
    CONSTRAINT chk_broadcasts_audience CHECK (
        (origin_type = 'PERSONAL'  AND audience IN ('FOLLOWERS', 'FRIENDS', 'PUBLIC')) OR
        (origin_type = 'COMMUNITY' AND audience IN ('MEMBERS', 'PUBLIC')) OR
        (origin_type = 'CHANNEL'   AND audience = 'CHANNEL')),
    CONSTRAINT chk_broadcasts_orientation CHECK (orientation IN ('LANDSCAPE', 'PORTRAIT')),
    CONSTRAINT chk_broadcasts_chat_mode CHECK (chat_mode IN ('OPEN', 'FOLLOWERS', 'MEMBERS', 'OFF')),
    CONSTRAINT chk_broadcasts_slow_mode CHECK (slow_mode_seconds BETWEEN 0 AND 300),
    CONSTRAINT chk_broadcasts_state CHECK (state IN ('DRAFT', 'STARTING', 'LIVE', 'RECONNECTING', 'ENDING',
        'ENDED', 'FAILED', 'CANCELLED')),
    CONSTRAINT chk_broadcasts_recording CHECK (recording_policy IN ('OFF', 'REPLAY')),
    CONSTRAINT chk_broadcasts_moderation CHECK (moderation_state IN ('NONE', 'LIMITED', 'REMOVED')),
    CONSTRAINT chk_broadcasts_title CHECK (char_length(title) BETWEEN 1 AND 140),
    CONSTRAINT chk_broadcasts_generation CHECK (generation >= 0),
    CONSTRAINT uq_broadcasts_stream_key UNIQUE (stream_key)
);
-- One active broadcast per host (product rule): start is idempotent on it.
CREATE UNIQUE INDEX uq_broadcasts_host_active ON broadcast.broadcasts (host_user_id)
    WHERE state IN ('STARTING', 'LIVE', 'RECONNECTING', 'ENDING');
-- Host history / profile "Live" tab.
CREATE INDEX idx_broadcasts_host ON broadcast.broadcasts (host_user_id, created_at DESC, id DESC);
-- Live Now shelves: live rows, newest start first, per scope and discoverable.
CREATE INDEX idx_broadcasts_live_discoverable ON broadcast.broadcasts (live_at DESC, id DESC)
    WHERE state IN ('LIVE', 'RECONNECTING') AND discoverable;
CREATE INDEX idx_broadcasts_live_community ON broadcast.broadcasts (community_id, live_at DESC, id DESC)
    WHERE state IN ('LIVE', 'RECONNECTING') AND community_id IS NOT NULL;
-- Reconciler: rows in a transitional state, oldest change first.
CREATE INDEX idx_broadcasts_transitional ON broadcast.broadcasts (updated_at, id)
    WHERE state IN ('STARTING', 'RECONNECTING', 'ENDING');

-- One encoder output per (broadcast, generation, profile, provider). The
-- provider's job id is stored; provider secrets are not.
CREATE TABLE broadcast.broadcast_outputs (
    id              uuid PRIMARY KEY,
    broadcast_id    uuid NOT NULL REFERENCES broadcast.broadcasts (id),
    generation      integer NOT NULL,
    provider        text NOT NULL,
    provider_ref    text,
    profile_key     text NOT NULL,
    state           text NOT NULL,
    failure_code    text,
    first_ready_at  timestamptz,
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now(),
    version         bigint NOT NULL DEFAULT 1,
    CONSTRAINT chk_broadcast_outputs_provider CHECK (provider IN ('LIVEKIT_EGRESS', 'RTMP_INGEST')),
    CONSTRAINT chk_broadcast_outputs_state CHECK (state IN ('REQUESTED', 'STARTING', 'ACTIVE', 'STOPPING', 'STOPPED', 'FAILED')),
    CONSTRAINT uq_broadcast_outputs UNIQUE (broadcast_id, generation, profile_key, provider)
);
CREATE INDEX idx_broadcast_outputs_reconcile ON broadcast.broadcast_outputs (state, updated_at)
    WHERE state IN ('REQUESTED', 'STARTING', 'ACTIVE', 'STOPPING');

CREATE TABLE broadcast.broadcast_roles (
    broadcast_id  uuid NOT NULL REFERENCES broadcast.broadcasts (id),
    user_id       uuid NOT NULL,
    role          text NOT NULL,
    state         text NOT NULL,
    granted_by    uuid NOT NULL,
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now(),
    version       bigint NOT NULL DEFAULT 1,
    CONSTRAINT pk_broadcast_roles PRIMARY KEY (broadcast_id, user_id, role),
    CONSTRAINT chk_broadcast_roles_role CHECK (role IN ('HOST', 'COHOST', 'MODERATOR')),
    CONSTRAINT chk_broadcast_roles_state CHECK (state IN ('INVITED', 'ACTIVE', 'DECLINED', 'REMOVED'))
);
CREATE INDEX idx_broadcast_roles_user ON broadcast.broadcast_roles (user_id, state);

CREATE TABLE broadcast.broadcast_recording_consents (
    broadcast_id    uuid NOT NULL REFERENCES broadcast.broadcasts (id),
    generation      integer NOT NULL,
    user_id         uuid NOT NULL,
    policy_version  text NOT NULL,
    granted_at      timestamptz NOT NULL,
    revoked_at      timestamptz,
    CONSTRAINT pk_broadcast_recording_consents PRIMARY KEY (broadcast_id, generation, user_id)
);

-- Append-only audit of moderation in a broadcast (bans, chat clears, stop).
CREATE TABLE broadcast.broadcast_moderation_actions (
    id              uuid PRIMARY KEY,
    broadcast_id    uuid NOT NULL REFERENCES broadcast.broadcasts (id),
    actor_user_id   uuid NOT NULL,
    target_user_id  uuid,
    action          text NOT NULL,
    reason          text,
    expires_at      timestamptz,
    created_at      timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT chk_broadcast_moderation_actions_action CHECK (action IN ('BAN_CHAT', 'UNBAN_CHAT', 'TIMEOUT_CHAT',
        'DELETE_MESSAGE', 'SLOW_MODE', 'DISABLE_GIFTS', 'ENABLE_GIFTS', 'FORCE_END'))
);
CREATE INDEX idx_broadcast_moderation_actions ON broadcast.broadcast_moderation_actions (broadcast_id, created_at DESC, id DESC);
-- Active chat bans in one broadcast (live lane admission check).
CREATE INDEX idx_broadcast_moderation_bans ON broadcast.broadcast_moderation_actions (broadcast_id, target_user_id)
    WHERE action IN ('BAN_CHAT', 'TIMEOUT_CHAT');

CREATE TABLE broadcast.outbox_events (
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
CREATE INDEX idx_broadcast_outbox_due ON broadcast.outbox_events (next_attempt_at, created_at)
    WHERE published_at IS NULL;

-- +goose Down
DROP TABLE IF EXISTS broadcast.outbox_events;
DROP TABLE IF EXISTS broadcast.broadcast_moderation_actions;
DROP TABLE IF EXISTS broadcast.broadcast_recording_consents;
DROP TABLE IF EXISTS broadcast.broadcast_roles;
DROP TABLE IF EXISTS broadcast.broadcast_outputs;
DROP TABLE IF EXISTS broadcast.broadcasts;
