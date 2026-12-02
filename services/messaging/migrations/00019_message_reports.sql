-- +goose Up
-- Message reports (GL-ADR-056). A member reports a message of a community
-- channel; moderators of that channel (MANAGE_MESSAGES, decided by Community)
-- work the queue and dismiss the reports or delete the message. One report
-- per (message, reporter); one decision closes every open report of the
-- message. Messaging owns the rows because the message is its aggregate;
-- community_id is copied from the message so the queue never asks another
-- schema.
CREATE TABLE messaging.message_reports (
    id              uuid        PRIMARY KEY,
    community_id    uuid        NOT NULL,
    channel_id      uuid        NOT NULL,
    message_id      uuid        NOT NULL,
    reporter_id     uuid        NOT NULL,
    reason          text        NOT NULL,
    note            text,
    state           text        NOT NULL DEFAULT 'OPEN',
    resolved_by     uuid,
    resolved_at     timestamptz,
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now(),
    version         bigint      NOT NULL DEFAULT 1,
    CONSTRAINT fk_message_reports_message FOREIGN KEY (message_id) REFERENCES messaging.messages (id) ON DELETE CASCADE,
    CONSTRAINT uq_message_reports_message_reporter UNIQUE (message_id, reporter_id),
    CONSTRAINT chk_message_reports_reason CHECK (reason IN ('SPAM', 'HARASSMENT', 'HATE', 'SEXUAL', 'VIOLENCE', 'SELF_HARM', 'MISINFORMATION', 'OTHER')),
    CONSTRAINT chk_message_reports_state CHECK (state IN ('OPEN', 'DISMISSED', 'ACTIONED')),
    CONSTRAINT chk_message_reports_note CHECK (note IS NULL OR char_length(note) <= 500),
    CONSTRAINT chk_message_reports_resolved CHECK ((state = 'OPEN') = (resolved_at IS NULL))
);

-- The queue: SELECT … WHERE community_id = $1 AND state = $2
--   AND channel_id = ANY($3) AND (created_at, id) < ($4, $5)
--   ORDER BY created_at DESC, id DESC LIMIT n
-- and the channel list of a queue (DISTINCT channel_id for one community and
-- state) is an index-only scan on the same prefix.
CREATE INDEX idx_message_reports_queue
    ON messaging.message_reports (community_id, state, created_at DESC, id DESC) INCLUDE (channel_id);

-- Closing a decision: UPDATE … WHERE message_id = $1 AND state = 'OPEN' uses
-- the leading column of uq_message_reports_message_reporter.

-- +goose Down
DROP TABLE IF EXISTS messaging.message_reports;
