-- +goose Up
-- Media Control, voice Phase 1 (GL-ADR-032, design Rev3 §7). LiveKit is the
-- SFU; these tables hold the authority LiveKit does not: who may be in which
-- room, with which admission fence. No audio, SDP, ICE or tokens are stored.

-- One logical call per voice channel at a time. generation increments when a
-- closed room reopens, so a provider room name is never reused.
CREATE TABLE media.media_sessions (
    id                  uuid PRIMARY KEY,
    context_type        text NOT NULL,
    context_id          uuid NOT NULL,
    community_id        uuid,
    generation          integer NOT NULL,
    provider_room_name  text NOT NULL,
    state               text NOT NULL,
    user_limit          smallint NOT NULL,
    opened_at           timestamptz NOT NULL,
    last_empty_at       timestamptz,
    closed_at           timestamptz,
    close_reason        text,
    created_at          timestamptz NOT NULL DEFAULT now(),
    updated_at          timestamptz NOT NULL DEFAULT now(),
    version             bigint NOT NULL DEFAULT 1,
    CONSTRAINT chk_media_sessions_context_type CHECK (context_type IN ('COMMUNITY_VOICE')),
    CONSTRAINT chk_media_sessions_state CHECK (state IN ('OPEN', 'CLOSED')),
    CONSTRAINT chk_media_sessions_user_limit CHECK (user_limit BETWEEN 1 AND 99),
    CONSTRAINT uq_media_sessions_generation UNIQUE (context_type, context_id, generation),
    CONSTRAINT uq_media_sessions_room UNIQUE (provider_room_name)
);
-- "the open room of this channel" (join) and its single-writer guarantee.
CREATE UNIQUE INDEX uq_media_sessions_open
    ON media.media_sessions (context_type, context_id) WHERE state = 'OPEN';
-- Reconciler: open rooms that went empty (close after the grace period).
CREATE INDEX idx_media_sessions_open_empty
    ON media.media_sessions (last_empty_at) WHERE state = 'OPEN';

-- The single authority for "one interactive voice connection per user": the
-- row is locked on every join/leave, fence only ever grows.
CREATE TABLE media.media_user_leases (
    user_id                uuid PRIMARY KEY,
    fence                  bigint NOT NULL DEFAULT 0,
    active_session_id      uuid REFERENCES media.media_sessions (id),
    active_participant_id  uuid,
    updated_at             timestamptz NOT NULL DEFAULT now(),
    version                bigint NOT NULL DEFAULT 1,
    CONSTRAINT chk_media_user_leases_fence CHECK (fence >= 0)
);

-- One row per admission (fence). provider_identity = 'u:{user}:f:{fence}'.
CREATE TABLE media.media_participants (
    id                 uuid PRIMARY KEY,
    session_id         uuid NOT NULL REFERENCES media.media_sessions (id),
    user_id            uuid NOT NULL,
    lease_fence        bigint NOT NULL,
    provider_identity  text NOT NULL,
    provider_sid       text,
    state              text NOT NULL,
    can_speak          boolean NOT NULL,
    self_mute          boolean NOT NULL DEFAULT false,
    self_deaf          boolean NOT NULL DEFAULT false,
    server_mute        boolean NOT NULL DEFAULT false,
    server_deaf        boolean NOT NULL DEFAULT false,
    idempotency_key    uuid NOT NULL,
    joined_at          timestamptz,
    left_at            timestamptz,
    leave_reason       text,
    created_at         timestamptz NOT NULL DEFAULT now(),
    updated_at         timestamptz NOT NULL DEFAULT now(),
    version            bigint NOT NULL DEFAULT 1,
    CONSTRAINT chk_media_participants_state CHECK (
        state IN ('CONNECTING', 'CONNECTED', 'LEFT', 'EXPIRED', 'REVOKED')
    ),
    CONSTRAINT chk_media_participants_left CHECK ((state IN ('LEFT', 'EXPIRED', 'REVOKED')) = (left_at IS NOT NULL)),
    CONSTRAINT uq_media_participants_fence UNIQUE (user_id, lease_fence),
    CONSTRAINT uq_media_participants_identity UNIQUE (session_id, provider_identity),
    CONSTRAINT uq_media_participants_idempotency UNIQUE (user_id, idempotency_key)
);
-- Roster and seat count of a room (active rows only: small partial index).
CREATE INDEX idx_media_participants_session_active
    ON media.media_participants (session_id, created_at)
    WHERE state IN ('CONNECTING', 'CONNECTED');
-- Reconciler: admissions that never connected.
CREATE INDEX idx_media_participants_connecting
    ON media.media_participants (created_at) WHERE state = 'CONNECTING';

-- Moderation audit (server mute/deafen, disconnect). Append-only.
CREATE TABLE media.media_moderation_actions (
    id              uuid PRIMARY KEY,
    session_id      uuid NOT NULL REFERENCES media.media_sessions (id),
    actor_user_id   uuid NOT NULL,
    target_user_id  uuid NOT NULL,
    action          text NOT NULL,
    created_at      timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT chk_media_moderation_actions_action CHECK (
        action IN ('SERVER_MUTE', 'SERVER_UNMUTE', 'SERVER_DEAFEN', 'SERVER_UNDEAFEN', 'DISCONNECT')
    )
);
CREATE INDEX idx_media_moderation_actions_session ON media.media_moderation_actions (session_id, created_at DESC);

-- LiveKit webhook dedup (events are at-least-once and may arrive out of order).
CREATE TABLE media.media_webhook_inbox (
    event_id     text PRIMARY KEY,
    event_type   text NOT NULL,
    received_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX idx_media_webhook_inbox_received ON media.media_webhook_inbox (received_at);

-- +goose Down
DROP TABLE IF EXISTS media.media_webhook_inbox;
DROP TABLE IF EXISTS media.media_moderation_actions;
DROP TABLE IF EXISTS media.media_participants;
DROP TABLE IF EXISTS media.media_user_leases;
DROP TABLE IF EXISTS media.media_sessions;
