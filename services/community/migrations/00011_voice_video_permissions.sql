-- +goose Up
-- Video in VOICE channels (GL-ADR-032 Phase 2): bit 30 STREAM (camera / live
-- video) and bit 31 SHARE_SCREEN are separate permissions. Owner decision:
-- every member has both by default (role.EveryoneDefaultAllow); admins can
-- take them away per role or per channel. Same idempotent shape as 00009.
SET LOCAL lock_timeout = '5s';

UPDATE community.community_roles
   SET allow_bits = allow_bits | (B'0000000000000000000000000000001100000000000000000000000000000000'
                                  || B'0000000000000000000000000000000000000000000000000000000000000000'),
       updated_at = now(),
       version = version + 1
 WHERE is_default
   AND (allow_bits & (B'0000000000000000000000000000001100000000000000000000000000000000'
                      || B'0000000000000000000000000000000000000000000000000000000000000000'))
       <> (B'0000000000000000000000000000001100000000000000000000000000000000'
           || B'0000000000000000000000000000000000000000000000000000000000000000');

-- +goose Down
-- Data-only and forward-only: the bits stay, because an admin may have set
-- them on purpose after this migration ran.
SELECT 1;
