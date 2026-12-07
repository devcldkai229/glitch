-- +goose Up
-- Lens C2 (GitHub sync): a file deleted upstream is announced to Search as
-- `lens.artifact.deleted` (ids only), and the optional webhook schedules a
-- poll by repo (contracts/events-lens.md, contracts/lens-api.md #13).

ALTER TABLE lens.outbox DROP CONSTRAINT chk_lens_outbox_type;
ALTER TABLE lens.outbox ADD CONSTRAINT chk_lens_outbox_type
    CHECK (event_type IN ('lens.artifact.ready', 'lens.artifact.deleted', 'lens.source.removed'));

-- Webhook: UPDATE lens.sources SET next_sync_at = now()
--   WHERE kind = 'GITHUB' AND repo_id = ANY($1) [AND branch = $2]
-- (installation_id lookups go through the same few rows per repo).
CREATE INDEX idx_sources_github_repo ON lens.sources (repo_id) WHERE kind = 'GITHUB';

-- +goose Down
DROP INDEX IF EXISTS lens.idx_sources_github_repo;
DELETE FROM lens.outbox WHERE event_type = 'lens.artifact.deleted';
ALTER TABLE lens.outbox DROP CONSTRAINT chk_lens_outbox_type;
ALTER TABLE lens.outbox ADD CONSTRAINT chk_lens_outbox_type
    CHECK (event_type IN ('lens.artifact.ready', 'lens.source.removed'));
