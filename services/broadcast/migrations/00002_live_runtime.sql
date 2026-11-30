-- +goose Up
-- GLITCH Live runtime (GL-ADR-040 M5): the encoder's per-generation publish
-- secret (SHA-256 only; the secret itself goes once to Egress in the RTMP URL),
-- why a broadcast failed, and the stage room the composite records.
SET LOCAL lock_timeout = '5s';

ALTER TABLE broadcast.broadcasts
    ADD COLUMN publish_secret_hash bytea,
    ADD COLUMN stage_room          text,
    ADD COLUMN failure_code        text,
    ADD CONSTRAINT chk_broadcasts_publish_secret CHECK (publish_secret_hash IS NULL OR octet_length(publish_secret_hash) = 32);

-- Query: origin auth looks a broadcast up by its path (uq_broadcasts_stream_key serves it).
-- Query: the ready watcher scans STARTING / LIVE / RECONNECTING rows (idx_broadcasts_transitional
-- covers STARTING / RECONNECTING; LIVE rows come from idx_broadcasts_live_discoverable /
-- idx_broadcasts_live_community or this one):
CREATE INDEX idx_broadcasts_live_all ON broadcast.broadcasts (live_at, id) WHERE state IN ('LIVE', 'RECONNECTING');

-- +goose Down
DROP INDEX broadcast.idx_broadcasts_live_all;
ALTER TABLE broadcast.broadcasts DROP CONSTRAINT chk_broadcasts_publish_secret,
    DROP COLUMN failure_code, DROP COLUMN stage_room, DROP COLUMN publish_secret_hash;
