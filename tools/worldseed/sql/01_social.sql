-- Friendships and follows between people who share a community.
BEGIN;
CREATE TEMP TABLE m ON COMMIT DROP AS
  SELECT cm.community_id, cm.user_id, greatest(cm.joined_at, u.created_at) AS at,
         row_number() OVER (PARTITION BY cm.community_id ORDER BY random()) AS rn
  FROM community.community_memberships cm JOIN identity.user_profiles u ON u.id = cm.user_id AND u.status = 'ACTIVE'
  WHERE cm.status = 'ACTIVE' AND cm.joined_at IS NOT NULL;
CREATE INDEX ON m (community_id, rn);
ANALYZE m;
CREATE TEMP TABLE pair ON COMMIT DROP AS
  SELECT DISTINCT ON (least(a.user_id, b.user_id), greatest(a.user_id, b.user_id))
         least(a.user_id, b.user_id) AS lo, greatest(a.user_id, b.user_id) AS hi, a.user_id AS req,
         pg_temp.after(greatest(a.at, b.at)) AS at, random() AS x
  FROM m a JOIN m b ON b.community_id = a.community_id AND b.rn = a.rn + 1 AND b.user_id <> a.user_id
  WHERE random() < :friend_p;
INSERT INTO identity.friendships (id, user_low_id, user_high_id, requester_user_id, status, requested_at, accepted_at, created_at, updated_at)
  SELECT pg_temp.u7(at), lo, hi, req, CASE WHEN x < 0.88 THEN 'ACCEPTED' ELSE 'PENDING' END, at,
         CASE WHEN x < 0.88 THEN at + interval '3 hours' * random() END, at, at
  FROM pair p
  WHERE NOT EXISTS (SELECT 1 FROM identity.user_blocks b WHERE (b.blocker_user_id, b.blocked_user_id) IN ((p.lo, p.hi), (p.hi, p.lo)))
ON CONFLICT DO NOTHING;
-- Friends of a friend become friends: without this, mutual friends would say nothing about who knows whom.
ANALYZE identity.friendships;
INSERT INTO identity.friendships (id, user_low_id, user_high_id, requester_user_id, status, requested_at, accepted_at, created_at, updated_at)
  SELECT pg_temp.u7(x.at), q.lo, q.hi, q.lo, 'ACCEPTED', x.at, x.at + interval '2 hours' * random(), x.at, x.at
  FROM (SELECT DISTINCT ON (least(a.v, b.v), greatest(a.v, b.v)) least(a.v, b.v) AS lo, greatest(a.v, b.v) AS hi, greatest(a.at, b.at) AS at
        FROM (SELECT user_low_id AS u, user_high_id AS v, accepted_at AS at FROM identity.friendships WHERE status = 'ACCEPTED'
              UNION ALL SELECT user_high_id, user_low_id, accepted_at FROM identity.friendships WHERE status = 'ACCEPTED') a
        JOIN (SELECT user_low_id AS u, user_high_id AS v, accepted_at AS at FROM identity.friendships WHERE status = 'ACCEPTED'
              UNION ALL SELECT user_high_id, user_low_id, accepted_at FROM identity.friendships WHERE status = 'ACCEPTED') b
          ON b.u = a.u AND a.v < b.v
        WHERE random() < :closure_p) q,
       LATERAL (SELECT pg_temp.after(q.at) AS at) x
  WHERE x.at < now() - interval '3 hours'
    AND NOT EXISTS (SELECT 1 FROM identity.user_blocks b WHERE (b.blocker_user_id, b.blocked_user_id) IN ((q.lo, q.hi), (q.hi, q.lo)))
ON CONFLICT DO NOTHING;
-- Followers: community owners draw most of them, the rest are peers.
INSERT INTO identity.user_follows (follower_id, followee_id, state, created_at, accepted_at, updated_at)
  SELECT m.user_id, c.owner_user_id, 'ACCEPTED', x.at, x.at, x.at
  FROM m JOIN community.communities c ON c.id = m.community_id AND c.owner_user_id <> m.user_id
  JOIN identity.user_profiles o ON o.id = c.owner_user_id AND o.status = 'ACTIVE' AND o.profile_visibility = 'PUBLIC',
  LATERAL (SELECT pg_temp.after(m.at) AS at) x WHERE random() < :owner_p
ON CONFLICT DO NOTHING;
INSERT INTO identity.user_follows (follower_id, followee_id, state, created_at, accepted_at, updated_at)
  SELECT a.user_id, b.user_id, CASE WHEN o.profile_visibility = 'PRIVATE' THEN 'PENDING' ELSE 'ACCEPTED' END,
         x.at, CASE WHEN o.profile_visibility <> 'PRIVATE' THEN x.at END, x.at
  FROM m a JOIN m b ON b.community_id = a.community_id AND b.rn = a.rn + 2 AND b.user_id <> a.user_id
  JOIN identity.user_profiles o ON o.id = b.user_id,
  LATERAL (SELECT pg_temp.after(greatest(a.at, b.at)) AS at) x WHERE random() < :peer_p
ON CONFLICT DO NOTHING;
COMMIT;
