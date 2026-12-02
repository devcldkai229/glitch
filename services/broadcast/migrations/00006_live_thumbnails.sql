-- +goose Up
-- Live Discovery thumbnails (GL-ADR-044): one small JPEG per live broadcast,
-- grabbed from the origin by the Broadcast watcher every ~30 s, so discovery
-- cards show the real picture without opening a media connection per card.
-- One row per broadcast, overwritten in place; it goes with its broadcast.
CREATE TABLE broadcast.broadcast_thumbnails (
    broadcast_id uuid PRIMARY KEY REFERENCES broadcast.broadcasts (id) ON DELETE CASCADE,
    generation   integer NOT NULL,
    image        bytea,
    taken_at     timestamptz,
    -- A replica claims the next grab (claimed_at) before running ffmpeg, so
    -- several API replicas never grab the same broadcast at once.
    claimed_at   timestamptz NOT NULL,
    CONSTRAINT chk_broadcast_thumbnails_size CHECK (image IS NULL OR octet_length(image) BETWEEN 1 AND 262144),
    CONSTRAINT chk_broadcast_thumbnails_taken CHECK ((image IS NULL) = (taken_at IS NULL))
);

-- +goose Down
DROP TABLE IF EXISTS broadcast.broadcast_thumbnails;
