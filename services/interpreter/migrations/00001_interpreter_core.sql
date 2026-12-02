-- +goose Up
-- AI-10 Interpreter (GL-ADR-062). Durable state is only the speech session
-- control plane and consent receipts. Captions and translations are transient
-- (Redis streams with a short TTL); no transcript is stored here.

CREATE TABLE interpreter.speech_sessions (
    id               uuid PRIMARY KEY,
    channel_id       uuid        NOT NULL,
    community_id     uuid        NOT NULL,
    room_name        text        NOT NULL,
    requested_by     uuid        NOT NULL,
    purposes         text        NOT NULL DEFAULT 'LIVE_CAPTION,LIVE_TRANSLATION',
    status           text        NOT NULL DEFAULT 'AWAITING_CONSENT',
    policy_version   integer     NOT NULL DEFAULT 1,
    -- Incremented when the roster changes or consent is withdrawn: segments
    -- and captions of an older epoch are dropped.
    capture_epoch    integer     NOT NULL DEFAULT 1,
    -- Worker lease: one writer per session, fenced.
    worker_id        text,
    lease_fence      bigint      NOT NULL DEFAULT 0,
    lease_expires_at timestamptz,
    end_reason       text,
    started_at       timestamptz,
    ended_at         timestamptz,
    created_at       timestamptz NOT NULL DEFAULT now(),
    updated_at       timestamptz NOT NULL DEFAULT now(),
    version          bigint      NOT NULL DEFAULT 1,
    CONSTRAINT chk_speech_sessions_status CHECK (status IN (
        'AWAITING_CONSENT', 'STARTING', 'ACTIVE', 'PAUSED_CONSENT', 'DEGRADED', 'STOPPING', 'ENDED', 'FAILED')),
    CONSTRAINT chk_speech_sessions_end_reason CHECK (end_reason IS NULL OR end_reason IN (
        'STOPPED', 'CONSENT_DECLINED', 'CONSENT_WITHDRAWN', 'ROOM_EMPTY', 'ROOM_CHANGED', 'CAPTURE_FAILED',
        'POLICY_DISABLED', 'EXPIRED')),
    CONSTRAINT chk_speech_sessions_ended CHECK ((status IN ('ENDED', 'FAILED')) = (ended_at IS NOT NULL))
);

-- One live session per voice channel (GET /v1/speech/channels/{id}/session).
CREATE UNIQUE INDEX uq_speech_sessions_live_channel
    ON interpreter.speech_sessions (channel_id)
    WHERE status NOT IN ('ENDED', 'FAILED');

-- Worker claim: sessions that need a capture worker, by lease expiry.
CREATE INDEX idx_speech_sessions_claim
    ON interpreter.speech_sessions (lease_expires_at NULLS FIRST)
    WHERE status IN ('STARTING', 'ACTIVE', 'DEGRADED', 'PAUSED_CONSENT', 'STOPPING');

-- Current decision of each participant (all-participant consent, AI-10 §4).
CREATE TABLE interpreter.speech_consents (
    session_id     uuid        NOT NULL CONSTRAINT fk_speech_consents_session REFERENCES interpreter.speech_sessions (id),
    user_id        uuid        NOT NULL,
    decision       text        NOT NULL,
    policy_version integer     NOT NULL,
    decided_at     timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (session_id, user_id),
    CONSTRAINT chk_speech_consents_decision CHECK (decision IN ('GRANTED', 'DECLINED', 'WITHDRAWN'))
);

-- Append-only consent receipts (security audit trail, never updated).
CREATE TABLE interpreter.speech_consent_events (
    id             uuid PRIMARY KEY,
    session_id     uuid        NOT NULL CONSTRAINT fk_speech_consent_events_session REFERENCES interpreter.speech_sessions (id),
    user_id        uuid        NOT NULL,
    decision       text        NOT NULL,
    policy_version integer     NOT NULL,
    capture_epoch  integer     NOT NULL,
    at             timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT chk_speech_consent_events_decision CHECK (decision IN ('GRANTED', 'DECLINED', 'WITHDRAWN'))
);

CREATE INDEX idx_speech_consent_events_session ON interpreter.speech_consent_events (session_id, at);

-- +goose Down
DROP TABLE interpreter.speech_consent_events;
DROP TABLE interpreter.speech_consents;
DROP TABLE interpreter.speech_sessions;
