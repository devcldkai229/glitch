-- +goose Up
-- VOICE channels (GL-ADR-032, Phase 1). A VOICE channel is a persistent
-- place: Media Control runs the call, Messaging serves its text chat on the
-- same channel id, Community stays the ACL authority.
--
-- channel_type: the wider CHECK is added NOT VALID (enforced on new writes, no
-- scan under the ACCESS EXCLUSIVE lock), then the old one is dropped;
-- 00010 validates. user_limit: NULL = product default (25), 1..25 when set.
SET LOCAL lock_timeout = '5s';

ALTER TABLE community.channels
    ADD CONSTRAINT chk_channels_channel_type_v2 CHECK (
        channel_type IN ('TEXT', 'ANNOUNCEMENT', 'LIVE', 'VOICE')
    ) NOT VALID;
ALTER TABLE community.channels DROP CONSTRAINT chk_channels_channel_type;

ALTER TABLE community.channels ADD COLUMN user_limit smallint;
ALTER TABLE community.channels
    ADD CONSTRAINT chk_channels_user_limit CHECK (
        user_limit IS NULL OR (user_limit BETWEEN 1 AND 25)
    ) NOT VALID;

-- New voice bits on every existing @everyone role (bit 25 CONNECT_VOICE,
-- bit 26 SPEAK), so current communities can use voice like new ones
-- (role.EveryoneDefaultAllow). Bit 0 is the leftmost bit of bit(128).
-- Idempotent; the roles table is small (one default role per community).
UPDATE community.community_roles
   SET allow_bits = allow_bits | (B'0000000000000000000000000110000000000000000000000000000000000000'
                                  || B'0000000000000000000000000000000000000000000000000000000000000000'),
       updated_at = now(),
       version = version + 1
 WHERE is_default
   AND (allow_bits & (B'0000000000000000000000000110000000000000000000000000000000000000'
                      || B'0000000000000000000000000000000000000000000000000000000000000000'))
       <> (B'0000000000000000000000000110000000000000000000000000000000000000'
           || B'0000000000000000000000000000000000000000000000000000000000000000');

-- +goose Down
ALTER TABLE community.channels DROP CONSTRAINT IF EXISTS chk_channels_user_limit;
ALTER TABLE community.channels DROP COLUMN IF EXISTS user_limit;
-- The narrow CHECK can only come back when no VOICE rows exist (local resets).
ALTER TABLE community.channels DROP CONSTRAINT IF EXISTS chk_channels_channel_type_v2;
ALTER TABLE community.channels
    ADD CONSTRAINT chk_channels_channel_type CHECK (
        channel_type IN ('TEXT', 'ANNOUNCEMENT', 'LIVE')
    ) NOT VALID;
