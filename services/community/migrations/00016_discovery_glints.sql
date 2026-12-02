-- +goose Up
-- Trending Glints read model (GL-ADR-038 M3b, GL-ADR-033 pattern). Fed by
-- the discovery consumer from Publishing events: only PUBLISHED, PUBLIC,
-- discoverable Glints (of PUBLIC communities when they have one) become
-- eligible. No caption, no author id: Publishing re-checks every id against
-- the viewer before showing it. Rows are versioned so a late event never
-- resurrects a removed Glint (eligible = false is a tombstone).
SET LOCAL lock_timeout = '5s';

CREATE TABLE community.discovery_glints (
    glint_id       uuid PRIMARY KEY,
    community_id   uuid,
    version        bigint NOT NULL,
    eligible       boolean NOT NULL,
    published_at   timestamptz NOT NULL,
    reactions      bigint NOT NULL DEFAULT 0,
    comments       bigint NOT NULL DEFAULT 0,
    counts_at      timestamptz,
    updated_at     timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT chk_discovery_glints_counts CHECK (reactions >= 0 AND comments >= 0)
);
-- Query: trending window (eligible AND published_at >= now()-7d), scored at read time.
CREATE INDEX idx_discovery_glints_window ON community.discovery_glints (published_at DESC) WHERE eligible;
-- Query: purge of old rows (published_at < now()-30d).
CREATE INDEX idx_discovery_glints_published ON community.discovery_glints (published_at);

-- +goose Down
DROP TABLE community.discovery_glints;
