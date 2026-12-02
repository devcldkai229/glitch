-- +goose Up
-- Home & Discover (GL-ADR-033).
-- 1. primary_language: the language a community mostly talks in (ISO 639-1,
--    or 'mul' for multilingual), set by admins; "Around the World" and the
--    language filter read it. NULL = not set. CHECK added NOT VALID (new
--    writes only); 00013 validates.
-- 2. Indexed topic filter without a second copy of the topics: a GIN index on
--    the settings->'topic_keys' expression serves `?` / `?|` lookups, so
--    settings.topic_keys stays the single source (no dual write).
-- 3. Discoverable set by language and size (public, active only).
SET LOCAL lock_timeout = '5s';

ALTER TABLE community.communities ADD COLUMN primary_language text;
ALTER TABLE community.communities
    ADD CONSTRAINT chk_communities_primary_language CHECK (
        primary_language IS NULL OR primary_language ~ '^[a-z]{2,3}$'
    ) NOT VALID;

-- Query: discovery listing filtered by topic (settings->'topic_keys' ?| $topics)
-- over PUBLIC ACTIVE communities.
CREATE INDEX idx_communities_topic_keys ON community.communities
    USING gin ((settings -> 'topic_keys'))
    WHERE visibility = 'PUBLIC' AND state = 'ACTIVE' AND deleted_at IS NULL;

-- Query: discovery listing filtered by language, ordered by member_count.
CREATE INDEX idx_communities_discoverable_lang ON community.communities (primary_language, member_count DESC, id)
    WHERE visibility = 'PUBLIC' AND state = 'ACTIVE' AND deleted_at IS NULL;

-- +goose Down
DROP INDEX IF EXISTS community.idx_communities_discoverable_lang;
DROP INDEX IF EXISTS community.idx_communities_topic_keys;
ALTER TABLE community.communities DROP CONSTRAINT IF EXISTS chk_communities_primary_language;
ALTER TABLE community.communities DROP COLUMN IF EXISTS primary_language;
