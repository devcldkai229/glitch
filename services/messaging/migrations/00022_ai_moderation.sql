-- +goose Up
-- AI moderation (GL-ADR-070). The Moderation service files its finding as one
-- more report of the message, so moderators keep one queue and one decision.
-- It may also hide the message (messages.moderation_state = 'RESTRICTED'):
-- reversible, decided by a person in the end.
ALTER TABLE messaging.message_reports
    ADD COLUMN source           text NOT NULL DEFAULT 'MEMBER',
    ADD COLUMN ai_category      text,
    ADD COLUMN ai_confidence    real,
    -- The text the AI looked at. A decision holds for that text only: an edit
    -- (higher revision) may be reported again, the same text may not.
    ADD COLUMN content_revision bigint,
    -- The author of a hidden message asks for a second look (FR-064).
    ADD COLUMN appeal_note      text,
    ADD COLUMN appealed_at      timestamptz,
    ADD CONSTRAINT chk_message_reports_source CHECK (source IN ('MEMBER', 'AI')),
    ADD CONSTRAINT chk_message_reports_ai CHECK (
        (source = 'AI') = (content_revision IS NOT NULL)
        AND (source = 'AI') = (ai_category IS NOT NULL)
        AND (ai_confidence IS NULL OR (source = 'AI' AND ai_confidence BETWEEN 0 AND 1))),
    ADD CONSTRAINT chk_message_reports_appeal CHECK (
        (appeal_note IS NULL OR appealed_at IS NOT NULL) AND (appeal_note IS NULL OR char_length(appeal_note) <= 500));
-- No new index: every read and write goes through uq_message_reports_message_reporter
-- (message_id first) or idx_message_reports_queue.

-- +goose Down
ALTER TABLE messaging.message_reports
    DROP CONSTRAINT chk_message_reports_appeal,
    DROP CONSTRAINT chk_message_reports_ai,
    DROP CONSTRAINT chk_message_reports_source,
    DROP COLUMN appealed_at,
    DROP COLUMN appeal_note,
    DROP COLUMN content_revision,
    DROP COLUMN ai_confidence,
    DROP COLUMN ai_category,
    DROP COLUMN source;
