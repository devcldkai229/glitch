-- +goose Up
-- What a reported message said when it was first reported (GL-ADR-068):
-- the tombstone of a deleted message clears its body, and the report's FK
-- cascade removed the report with a physically deleted message. Written by
-- the report insert. Read only by operators holding messaging.report.read,
-- every read audited. Kept 180 days (default until the owner decides D9);
-- gone earlier when its author is erased and no report of it is open.
CREATE TABLE messaging.report_evidence (
    message_id     uuid PRIMARY KEY,
    community_id   uuid NOT NULL,
    channel_id     uuid NOT NULL,
    author_user_id uuid,
    body_text      text,
    attachments    jsonb NOT NULL DEFAULT '[]'::jsonb,
    message_at     timestamptz NOT NULL,
    captured_at    timestamptz NOT NULL DEFAULT now(),
    purge_after    timestamptz NOT NULL DEFAULT now() + interval '180 days'
);
-- Serves the purge (DELETE ... WHERE purge_after < now()).
CREATE INDEX idx_report_evidence_purge ON messaging.report_evidence (purge_after);
-- Serves the erasure of an author.
CREATE INDEX idx_report_evidence_author ON messaging.report_evidence (author_user_id);

ALTER TABLE messaging.message_reports DROP CONSTRAINT fk_message_reports_message;
-- The operators' queue spans communities, newest first.
CREATE INDEX idx_message_reports_ops_queue ON messaging.message_reports (state, id DESC);

-- +goose Down
DROP INDEX IF EXISTS messaging.idx_message_reports_ops_queue;
ALTER TABLE messaging.message_reports ADD CONSTRAINT fk_message_reports_message
    FOREIGN KEY (message_id) REFERENCES messaging.messages (id) ON DELETE CASCADE NOT VALID;
DROP TABLE IF EXISTS messaging.report_evidence;
