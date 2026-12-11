-- +goose Up
-- An operator's retirement of a catalogue item (GL-ADR-068) holds: the
-- catalogue sync publishes listed items again, except these.
ALTER TABLE cosmetics.items ADD COLUMN ops_retired_at timestamptz;

-- +goose Down
ALTER TABLE cosmetics.items DROP COLUMN ops_retired_at;
