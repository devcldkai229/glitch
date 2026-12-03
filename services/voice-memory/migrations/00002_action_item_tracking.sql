-- +goose Up
-- Confirmed action items become trackable follow-ups (AI-11 §10, owner
-- decision 2026-12-03: kept inside Voice Memory, no Task service yet).
-- An item is DONE when done_at is set; reopening clears it. Only CONFIRMED
-- ACTION items can be done. The partial index serves "my action items":
-- WHERE assignee_id = $1 AND kind = 'ACTION' AND state = 'CONFIRMED'
-- ORDER BY confirmed_at DESC, id (keyset), split by done_at IS [NOT] NULL.
SET LOCAL lock_timeout = '5s';

ALTER TABLE voice_memory.items ADD COLUMN done_at timestamptz;
ALTER TABLE voice_memory.items ADD COLUMN done_by uuid;
ALTER TABLE voice_memory.items
    ADD CONSTRAINT chk_vm_items_done CHECK (
        (done_by IS NULL) = (done_at IS NULL)
        AND (done_at IS NULL OR (kind = 'ACTION' AND state = 'CONFIRMED'))
    );

CREATE INDEX idx_vm_items_assignee_actions
    ON voice_memory.items (assignee_id, confirmed_at DESC, id)
    WHERE kind = 'ACTION' AND state = 'CONFIRMED';

-- +goose Down
DROP INDEX IF EXISTS voice_memory.idx_vm_items_assignee_actions;
ALTER TABLE voice_memory.items DROP CONSTRAINT IF EXISTS chk_vm_items_done;
ALTER TABLE voice_memory.items DROP COLUMN IF EXISTS done_by;
ALTER TABLE voice_memory.items DROP COLUMN IF EXISTS done_at;
