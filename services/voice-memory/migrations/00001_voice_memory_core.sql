-- +goose Up
-- AI-11 Voice Memory (GL-ADR-064). Owns meeting sessions, their consent
-- receipts (purpose MEETING_NOTES, separate from AI-10 live captions), the
-- durable transcript of final segments with explicit coverage gaps, the
-- structured memory (decisions, action items, topics, open questions) with
-- evidence, versioned report artifacts and an outbox for domain events.
-- No raw audio is stored. Cross-context references are plain IDs.

CREATE TABLE voice_memory.sessions (
    id               uuid PRIMARY KEY,
    channel_id       uuid        NOT NULL,
    community_id     uuid        NOT NULL,
    room_name        text        NOT NULL,
    requested_by     uuid        NOT NULL,
    title            text,
    status           text        NOT NULL DEFAULT 'AWAITING_CONSENT',
    policy_version   integer     NOT NULL,
    -- Incremented on roster or consent changes: segments of older epochs are dropped.
    capture_epoch    integer     NOT NULL DEFAULT 1,
    worker_id        text,
    lease_fence      bigint      NOT NULL DEFAULT 0,
    lease_expires_at timestamptz,
    end_reason       text,
    -- PRIVATE: participants, each limited to the time they were present.
    -- CHANNEL: published by the requester or a channel manager to members
    -- who can read the channel's history (checked on every read).
    visibility       text        NOT NULL DEFAULT 'PRIVATE',
    published_by     uuid,
    published_at     timestamptz,
    started_at       timestamptz,
    capture_ended_at timestamptz,
    finalized_at     timestamptz,
    retain_until     timestamptz,
    created_at       timestamptz NOT NULL DEFAULT now(),
    updated_at       timestamptz NOT NULL DEFAULT now(),
    version          bigint      NOT NULL DEFAULT 1,
    CONSTRAINT chk_vm_sessions_status CHECK (status IN (
        'AWAITING_CONSENT', 'STARTING', 'ACTIVE', 'PAUSED_CONSENT', 'DEGRADED', 'FINALIZING',
        'READY', 'PARTIAL', 'FAILED', 'DELETING', 'DELETED')),
    CONSTRAINT chk_vm_sessions_end_reason CHECK (end_reason IS NULL OR end_reason IN (
        'STOPPED', 'CONSENT_DECLINED', 'CONSENT_WITHDRAWN', 'ROOM_EMPTY', 'CAPTURE_FAILED', 'POLICY_DISABLED',
        'EXPIRED', 'MAX_DURATION', 'KILL_SWITCH', 'NO_SPEECH')),
    CONSTRAINT chk_vm_sessions_visibility CHECK (visibility IN ('PRIVATE', 'CHANNEL')),
    CONSTRAINT chk_vm_sessions_published CHECK ((visibility = 'CHANNEL') = (published_at IS NOT NULL))
);

-- One live (capturing or waiting) memory session per voice channel.
CREATE UNIQUE INDEX uq_vm_sessions_live_channel
    ON voice_memory.sessions (channel_id)
    WHERE status IN ('AWAITING_CONSENT', 'STARTING', 'ACTIVE', 'PAUSED_CONSENT', 'DEGRADED');

-- Worker claim: sessions that need capture, finalization or purge, by lease expiry.
CREATE INDEX idx_vm_sessions_claim
    ON voice_memory.sessions (lease_expires_at NULLS FIRST)
    WHERE status IN ('STARTING', 'ACTIVE', 'PAUSED_CONSENT', 'DEGRADED', 'FINALIZING', 'DELETING');

-- Meeting history of a channel, newest first (keyset on created_at, id).
CREATE INDEX idx_vm_sessions_channel_history
    ON voice_memory.sessions (channel_id, created_at DESC, id DESC)
    WHERE status <> 'DELETED';

-- Retention sweep.
CREATE INDEX idx_vm_sessions_retain
    ON voice_memory.sessions (retain_until)
    WHERE status IN ('READY', 'PARTIAL', 'FAILED');

-- Current decision of each participant (all-participant consent).
CREATE TABLE voice_memory.consents (
    session_id     uuid        NOT NULL CONSTRAINT fk_vm_consents_session REFERENCES voice_memory.sessions (id),
    user_id        uuid        NOT NULL,
    decision       text        NOT NULL,
    policy_version integer     NOT NULL,
    decided_at     timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (session_id, user_id),
    CONSTRAINT chk_vm_consents_decision CHECK (decision IN ('GRANTED', 'DECLINED', 'WITHDRAWN'))
);

-- Append-only consent receipts (purpose MEETING_NOTES), kept after a purge.
CREATE TABLE voice_memory.consent_events (
    id             uuid PRIMARY KEY,
    session_id     uuid        NOT NULL CONSTRAINT fk_vm_consent_events_session REFERENCES voice_memory.sessions (id),
    user_id        uuid        NOT NULL,
    purpose        text        NOT NULL DEFAULT 'MEETING_NOTES',
    decision       text        NOT NULL,
    policy_version integer     NOT NULL,
    capture_epoch  integer     NOT NULL,
    at             timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT chk_vm_consent_events_decision CHECK (decision IN ('GRANTED', 'DECLINED', 'WITHDRAWN')),
    CONSTRAINT chk_vm_consent_events_purpose CHECK (purpose = 'MEETING_NOTES')
);

CREATE INDEX idx_vm_consent_events_session ON voice_memory.consent_events (session_id, at);

-- When each participant was present and capturable (GRANTED, in the room,
-- session capturing), on the session timeline. A user who joined late sees
-- only what was said while they were there (history policy PRESENT_ONLY).
CREATE TABLE voice_memory.presence (
    id         uuid PRIMARY KEY,
    session_id uuid        NOT NULL CONSTRAINT fk_vm_presence_session REFERENCES voice_memory.sessions (id),
    user_id    uuid        NOT NULL,
    from_ms    bigint      NOT NULL,
    to_ms      bigint,
    CONSTRAINT chk_vm_presence_range CHECK (from_ms >= 0 AND (to_ms IS NULL OR to_ms >= from_ms))
);

-- At most one open interval per participant.
CREATE UNIQUE INDEX uq_vm_presence_open ON voice_memory.presence (session_id, user_id) WHERE to_ms IS NULL;
CREATE INDEX idx_vm_presence_user ON voice_memory.presence (session_id, user_id, from_ms);

-- Final transcript segments. Idempotent on (session_id, segment_id, revision);
-- the id is allocated before inference so a retry dedups. `search_text` is the
-- accent-folded lower-case text Python writes, so Vietnamese matches with or
-- without diacritics without an extension.
CREATE TABLE voice_memory.segments (
    session_id     uuid        NOT NULL CONSTRAINT fk_vm_segments_session REFERENCES voice_memory.sessions (id),
    segment_id     uuid        NOT NULL,
    revision       integer     NOT NULL DEFAULT 1,
    is_current     boolean     NOT NULL DEFAULT true,
    participant_id uuid        NOT NULL,
    track_sid      text        NOT NULL,
    track_epoch    integer     NOT NULL,
    capture_epoch  integer     NOT NULL,
    start_ms       bigint      NOT NULL,
    end_ms         bigint      NOT NULL,
    language       text        NOT NULL,
    text           text        NOT NULL,
    search_text    text        NOT NULL,
    search_tsv     tsvector GENERATED ALWAYS AS (to_tsvector('simple', search_text)) STORED,
    model_ref      text        NOT NULL,
    created_at     timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (session_id, segment_id, revision),
    CONSTRAINT chk_vm_segments_range CHECK (start_ms >= 0 AND end_ms >= start_ms),
    CONSTRAINT chk_vm_segments_language CHECK (language IN ('vi', 'en'))
);

-- Timeline reads and window building (current revisions only).
CREATE INDEX idx_vm_segments_timeline
    ON voice_memory.segments (session_id, start_ms, segment_id)
    WHERE is_current;
CREATE INDEX idx_vm_segments_tsv ON voice_memory.segments USING gin (search_tsv);

-- Coverage gaps: what was not captured and why (never a false 100 %).
CREATE TABLE voice_memory.gaps (
    id             uuid PRIMARY KEY,
    session_id     uuid        NOT NULL CONSTRAINT fk_vm_gaps_session REFERENCES voice_memory.sessions (id),
    participant_id uuid,
    start_ms       bigint      NOT NULL,
    end_ms         bigint      NOT NULL,
    reason         text        NOT NULL,
    created_at     timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT chk_vm_gaps_range CHECK (start_ms >= 0 AND end_ms >= start_ms),
    CONSTRAINT chk_vm_gaps_reason CHECK (reason IN (
        'CONSENT_PENDING', 'QUEUE_FULL', 'STT_ERROR', 'WORKER_RESTART', 'CAPTURE_LOST', 'EPOCH_STALE'))
);

CREATE INDEX idx_vm_gaps_session ON voice_memory.gaps (session_id, start_ms);

-- Analysis windows (map jobs). One row per sealed window; the input digest
-- makes a re-run idempotent.
CREATE TABLE voice_memory.windows (
    id              uuid PRIMARY KEY,
    session_id      uuid        NOT NULL CONSTRAINT fk_vm_windows_session REFERENCES voice_memory.sessions (id),
    seq             integer     NOT NULL,
    start_ms        bigint      NOT NULL,
    end_ms          bigint      NOT NULL,
    input_digest    text        NOT NULL,
    status          text        NOT NULL DEFAULT 'QUEUED',
    attempts        integer     NOT NULL DEFAULT 0,
    next_attempt_at timestamptz NOT NULL DEFAULT now(),
    notes           text,
    model_ref       text,
    prompt_version  text        NOT NULL,
    rejected        integer     NOT NULL DEFAULT 0,
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now(),
    UNIQUE (session_id, seq),
    CONSTRAINT chk_vm_windows_status CHECK (status IN ('QUEUED', 'RUNNING', 'SUCCEEDED', 'FAILED')),
    CONSTRAINT chk_vm_windows_range CHECK (end_ms >= start_ms)
);

-- Runnable windows by due time.
CREATE INDEX idx_vm_windows_runnable
    ON voice_memory.windows (next_attempt_at)
    WHERE status IN ('QUEUED', 'RUNNING');

-- Structured memory. Every item cites the segments it rests on; the reducer
-- (not the model) enforces the lifecycle. Owner/deadline stay null unless
-- said; the original time phrase is kept.
CREATE TABLE voice_memory.items (
    id               uuid PRIMARY KEY,
    session_id       uuid        NOT NULL CONSTRAINT fk_vm_items_session REFERENCES voice_memory.sessions (id),
    kind             text        NOT NULL,
    item_key         text        NOT NULL,
    state            text        NOT NULL,
    statement        text        NOT NULL,
    assignee_id      uuid,
    due_phrase       text,
    evidence         uuid[]      NOT NULL,
    first_ms         bigint      NOT NULL,
    last_ms          bigint      NOT NULL,
    supersedes_id    uuid,
    confirmed_by     uuid,
    confirmed_at     timestamptz,
    created_at       timestamptz NOT NULL DEFAULT now(),
    updated_at       timestamptz NOT NULL DEFAULT now(),
    version          bigint      NOT NULL DEFAULT 1,
    UNIQUE (session_id, kind, item_key),
    CONSTRAINT chk_vm_items_kind CHECK (kind IN ('DECISION', 'ACTION', 'TOPIC', 'QUESTION')),
    CONSTRAINT chk_vm_items_state CHECK (state IN (
        'PROPOSED', 'CONTESTED', 'AGREED_IN_TRANSCRIPT', 'NEEDS_CONFIRMATION', 'SUPERSEDED', 'REVOKED',
        'CONFIRMED_BY_USER', 'CANDIDATE', 'CONFIRMED', 'REJECTED', 'OPEN', 'ANSWERED', 'NOTED')),
    CONSTRAINT chk_vm_items_evidence CHECK (cardinality(evidence) > 0),
    CONSTRAINT chk_vm_items_confirmed CHECK ((confirmed_by IS NULL) = (confirmed_at IS NULL))
);

CREATE INDEX idx_vm_items_session ON voice_memory.items (session_id, kind, first_ms);

-- Append-only item history (who or which window moved it).
CREATE TABLE voice_memory.item_events (
    id         uuid PRIMARY KEY,
    item_id    uuid        NOT NULL CONSTRAINT fk_vm_item_events_item REFERENCES voice_memory.items (id),
    from_state text,
    to_state   text        NOT NULL,
    window_seq integer,
    actor_id   uuid,
    at         timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX idx_vm_item_events_item ON voice_memory.item_events (item_id, at);

-- Versioned report artifacts (summary, chapters, coverage).
CREATE TABLE voice_memory.artifacts (
    id             uuid PRIMARY KEY,
    session_id     uuid        NOT NULL CONSTRAINT fk_vm_artifacts_session REFERENCES voice_memory.sessions (id),
    kind           text        NOT NULL DEFAULT 'REPORT',
    revision       integer     NOT NULL,
    status         text        NOT NULL,
    content        jsonb       NOT NULL,
    model_ref      text,
    prompt_version text        NOT NULL,
    created_at     timestamptz NOT NULL DEFAULT now(),
    UNIQUE (session_id, kind, revision),
    CONSTRAINT chk_vm_artifacts_kind CHECK (kind IN ('REPORT')),
    CONSTRAINT chk_vm_artifacts_status CHECK (status IN ('READY', 'PARTIAL'))
);

-- Transactional outbox for domain events (relayed to SNS by the worker).
CREATE TABLE voice_memory.outbox (
    id              uuid PRIMARY KEY,
    event_type      text        NOT NULL,
    community_id    uuid        NOT NULL,
    channel_id      uuid        NOT NULL,
    payload         jsonb       NOT NULL,
    traceparent     text,
    created_at      timestamptz NOT NULL DEFAULT now(),
    published_at    timestamptz,
    attempts        integer     NOT NULL DEFAULT 0,
    next_attempt_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX idx_vm_outbox_pending ON voice_memory.outbox (next_attempt_at) WHERE published_at IS NULL;

-- +goose Down
DROP TABLE voice_memory.outbox;
DROP TABLE voice_memory.artifacts;
DROP TABLE voice_memory.item_events;
DROP TABLE voice_memory.items;
DROP TABLE voice_memory.windows;
DROP TABLE voice_memory.gaps;
DROP TABLE voice_memory.segments;
DROP TABLE voice_memory.presence;
DROP TABLE voice_memory.consent_events;
DROP TABLE voice_memory.consents;
DROP TABLE voice_memory.sessions;
