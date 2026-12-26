-- Read-only EXPLAIN of the reads most likely to degrade, on the heaviest rows
-- of the local database. Run by hand:
--   docker exec -i glitch-postgres psql -U glitch -d glitch -XqAt < tools/load/explain.sql
BEGIN READ ONLY;
SET LOCAL statement_timeout = '20s';
SELECT channel_id AS ch, last_seq AS seq FROM messaging.channel_sequences ORDER BY last_seq DESC LIMIT 1 \gset
SELECT recipient_user_id AS nu FROM notification.notifications GROUP BY 1 ORDER BY count(*) DESC LIMIT 1 \gset
SELECT id AS com FROM community.communities WHERE state = 'ACTIVE' ORDER BY member_count DESC LIMIT 1 \gset
SELECT follower_id AS fan FROM identity.user_follows GROUP BY 1 ORDER BY count(*) DESC LIMIT 1 \gset

\echo '## history: middle of the biggest channel'
EXPLAIN (ANALYZE, BUFFERS, COSTS OFF) SELECT * FROM messaging.messages WHERE channel_id = :'ch' AND channel_seq < :seq / 2 AND thread_root_message_id IS NULL ORDER BY channel_seq DESC LIMIT 50;
\echo '## inbox: page 300 of the fullest inbox'
SELECT created_at AS nat, id AS nid FROM notification.notifications WHERE recipient_user_id = :'nu' ORDER BY created_at DESC, id DESC OFFSET 9000 LIMIT 1 \gset
EXPLAIN (ANALYZE, BUFFERS, COSTS OFF) SELECT * FROM notification.notifications WHERE recipient_user_id = :'nu' AND (created_at, id) < (:'nat', :'nid') ORDER BY created_at DESC, id DESC LIMIT 30;
\echo '## inbox: unread badge'
EXPLAIN (ANALYZE, BUFFERS, COSTS OFF) SELECT count(*) FROM (SELECT 1 FROM notification.notifications WHERE recipient_user_id = :'nu' AND read_at IS NULL LIMIT 100) x;
\echo '## members: deep page of the biggest community'
SELECT joined_at AS mat, id AS mid FROM community.community_memberships WHERE community_id = :'com' AND status = 'ACTIVE' AND joined_at IS NOT NULL ORDER BY joined_at, id OFFSET 5000 LIMIT 1 \gset
EXPLAIN (ANALYZE, BUFFERS, COSTS OFF) SELECT id, user_id FROM community.community_memberships WHERE community_id = :'com' AND status = 'ACTIVE' AND joined_at IS NOT NULL AND (joined_at, id) > (:'mat', :'mid') ORDER BY joined_at, id LIMIT 50;
\echo '## following feed: everyone the busiest follower follows'
EXPLAIN (ANALYZE, BUFFERS, COSTS OFF) SELECT g.id FROM publishing.glints g WHERE g.author_user_id = ANY(ARRAY(SELECT followee_id FROM identity.user_follows WHERE follower_id = :'fan')) AND g.origin_type = 'PERSONAL' AND g.state = 'PUBLISHED' ORDER BY g.published_at DESC, g.id DESC LIMIT 20;
\echo '## leaderboard rebuild, all time'
EXPLAIN (ANALYZE, BUFFERS, COSTS OFF) SELECT recipient_id, sum(total_units), sum(quantity) FROM commerce.gift_sends WHERE state = 'COMMITTED' AND created_at >= '2000-01-01' AND created_at < '2100-01-01' GROUP BY 1 ORDER BY 2 DESC, 1 LIMIT 10000;
\echo '## leaderboard rebuild, this week'
EXPLAIN (ANALYZE, BUFFERS, COSTS OFF) SELECT recipient_id, sum(total_units), sum(quantity) FROM commerce.gift_sends WHERE state = 'COMMITTED' AND created_at >= now() - interval '7 days' AND created_at < now() GROUP BY 1 ORDER BY 2 DESC, 1 LIMIT 10000;
ROLLBACK;
