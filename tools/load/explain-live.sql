-- Hot GLITCH Live queries (exact SQL from the stores), run by tools/load/perfdb.py sql.
-- Hot broadcast: md5('b'||1); a viewer: md5('u'||7); a sender wallet: md5('w'||7).
\pset pager off
\echo '== Q1 GetByStreamKey (origin/edge auth, every HLS miss)'
EXPLAIN (ANALYZE, BUFFERS, COSTS OFF) SELECT id, state, generation FROM broadcast.broadcasts b WHERE b.stream_key = md5('k1')||md5('kk1');
\echo '== Q2 Get by id (playback, ticket)'
EXPLAIN (ANALYZE, BUFFERS, COSTS OFF) SELECT id, state FROM broadcast.broadcasts b WHERE b.id = md5('b1')::uuid;
\echo '== Q3 ChatBanned (ticket)'
EXPLAIN (ANALYZE, BUFFERS, COSTS OFF) SELECT action, expires_at FROM broadcast.broadcast_moderation_actions
  WHERE broadcast_id = md5('b1')::uuid AND target_user_id = md5('u7')::uuid AND action IN ('BAN_CHAT', 'UNBAN_CHAT', 'TIMEOUT_CHAT')
  ORDER BY created_at DESC, id DESC LIMIT 1;
\echo '== Q4 WatchBans (playback, ticket, origin auth; cached 3 s per instance)'
EXPLAIN (ANALYZE, BUFFERS, COSTS OFF) SELECT target_user_id FROM (
    SELECT DISTINCT ON (target_user_id) target_user_id, action FROM broadcast.broadcast_moderation_actions
    WHERE broadcast_id = md5('b1')::uuid AND action IN ('BAN_WATCH', 'UNBAN_WATCH') AND target_user_id IS NOT NULL
    ORDER BY target_user_id, created_at DESC, id DESC) last WHERE action = 'BAN_WATCH';
\echo '== Q5 ListLive discoverable (Home / Discover / Live tab)'
EXPLAIN (ANALYZE, BUFFERS, COSTS OFF) SELECT id FROM broadcast.broadcasts b
  WHERE b.state IN ('LIVE', 'RECONNECTING') AND b.discoverable ORDER BY b.live_at DESC, b.id DESC LIMIT 50;
\echo '== Q6 Running (reconciler)'
EXPLAIN (ANALYZE, BUFFERS, COSTS OFF) SELECT id FROM broadcast.broadcasts b
  WHERE b.state IN ('STARTING', 'LIVE', 'RECONNECTING') ORDER BY b.updated_at, b.id LIMIT 100;
\echo '== Q7 gift send: idempotency probe'
EXPLAIN (ANALYZE, BUFFERS, COSTS OFF) SELECT EXISTS (SELECT 1 FROM commerce.ledger_transactions WHERE actor_id = md5('u7')::uuid AND idempotency_key = 'synthetic-7');
\echo '== Q8 gift send: sender wallet lock'
EXPLAIN (ANALYZE, BUFFERS, COSTS OFF) SELECT balance_cache FROM commerce.wallet_accounts WHERE id = md5('w7')::uuid FOR UPDATE;
\echo '== Q9 my gift receipts (keyset page)'
EXPLAIN (ANALYZE, BUFFERS, COSTS OFF) SELECT s.id FROM commerce.gift_sends s WHERE s.sender_id = md5('u7')::uuid
  ORDER BY s.created_at DESC, s.id DESC LIMIT 20;
\echo '== Q10 a broadcast''s gifts (host earnings, newest first)'
EXPLAIN (ANALYZE, BUFFERS, COSTS OFF) SELECT s.id FROM commerce.gift_sends s WHERE s.broadcast_id = md5('b1')::uuid
  ORDER BY s.created_at DESC, s.id DESC LIMIT 50;
