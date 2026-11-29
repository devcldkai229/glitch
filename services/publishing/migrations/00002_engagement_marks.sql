-- +goose Up
-- Last engagement totals the relay announced per discoverable Glint
-- (glint.engagement, GL-ADR-038 M3b). The relay compares them with the live
-- counters every minute and emits one event per changed Glint, instead of
-- one event per reaction or comment.
SET LOCAL lock_timeout = '5s';

CREATE TABLE publishing.engagement_marks (
    glint_id    uuid PRIMARY KEY REFERENCES publishing.glints (id) ON DELETE CASCADE,
    reactions   bigint NOT NULL,
    comments    bigint NOT NULL,
    emitted_at  timestamptz NOT NULL
);

-- +goose Down
DROP TABLE publishing.engagement_marks;
