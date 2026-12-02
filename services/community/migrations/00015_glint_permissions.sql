-- +goose Up
-- Glints (GL-ADR-038): bit 32 PUBLISH_GLINTS (members may publish a Glint in a
-- community / channel they can read) is on for @everyone by default; bit 33
-- MANAGE_GLINTS (pin / feature / remove others' Glints) stays off and is
-- granted per role. Same idempotent, data-only shape as 00011.
SET LOCAL lock_timeout = '5s';

UPDATE community.community_roles
   SET allow_bits = allow_bits | (B'0000000000000000000000000000000010000000000000000000000000000000'
                                  || B'0000000000000000000000000000000000000000000000000000000000000000'),
       updated_at = now(),
       version = version + 1
 WHERE is_default
   AND (allow_bits & (B'0000000000000000000000000000000010000000000000000000000000000000'
                      || B'0000000000000000000000000000000000000000000000000000000000000000'))
       <> (B'0000000000000000000000000000000010000000000000000000000000000000'
           || B'0000000000000000000000000000000000000000000000000000000000000000');

-- +goose Down
-- Data-only and forward-only: an admin may have set the bit on purpose.
SELECT 1;
