-- Cosmetics owned and worn, voice-room history, message reports.
BEGIN;
CREATE TEMP TABLE it ON COMMIT DROP AS
  SELECT i.id AS item_id, i.current_revision, s.slot_key, row_number() OVER (PARTITION BY s.slot_key ORDER BY i.id) AS k,
         count(*) OVER (PARTITION BY s.slot_key) AS total
  FROM cosmetics.items i JOIN cosmetics.item_slots s ON s.item_id = i.id WHERE i.status = 'PUBLISHED' AND i.kind <> 'GIFT_EFFECT';
CREATE TEMP TABLE wear ON COMMIT DROP AS
  SELECT DISTINCT ON (user_id, slot_key) user_id, it.slot_key, it.item_id, it.current_revision, pg_temp.after(created_at) AS at
  FROM (SELECT u.id AS user_id, greatest(u.created_at, now() - interval '20 days') AS created_at, s.slot_key, random() AS x
        FROM identity.user_profiles u, (SELECT DISTINCT slot_key FROM it) s
        WHERE u.status = 'ACTIVE' AND abs(hashtext(u.id::text)) % 100 < 18 AND random() < 0.4
          AND NOT EXISTS (SELECT 1 FROM cosmetics.loadouts l WHERE l.user_id = u.id)) q
  JOIN it ON it.slot_key = q.slot_key AND it.k = 1 + floor(q.x * it.total)::int;
INSERT INTO cosmetics.grants (id, user_id, item_id, source_type, grant_key, valid_from, created_at)
  SELECT pg_temp.u7(at), user_id, item_id, 'LAUNCH_GIFT', 'launch:' || user_id || ':' || item_id, at, at FROM wear ON CONFLICT DO NOTHING;
INSERT INTO cosmetics.loadouts (id, user_id, created_at, updated_at)
  SELECT pg_temp.u7(min(at)), user_id, min(at), min(at) FROM wear GROUP BY user_id ON CONFLICT DO NOTHING;
INSERT INTO cosmetics.equipped_slots (loadout_id, slot_key, item_id, item_revision, equipped_at)
  SELECT l.id, w.slot_key, w.item_id, w.current_revision, w.at FROM wear w JOIN cosmetics.loadouts l ON l.user_id = w.user_id ON CONFLICT DO NOTHING;

-- Voice: closed calls, 2-9 members each, in the community's voice channel.
CREATE TEMP TABLE vs ON COMMIT DROP AS
  SELECT pg_temp.u7(at) AS id, s.*, 1000 + row_number() OVER (PARTITION BY channel_id ORDER BY at) AS gen FROM (
    SELECT c.id AS channel_id, c.community_id, pg_temp.after(greatest(c.created_at, now() - interval '200 days')) AS at,
           interval '8 minutes' + interval '150 minutes' * power(random(), 2) AS len, 2 + floor(power(random(), 2) * 8)::int AS want
    FROM community.channels c, generate_series(1, abs(hashtext('v' || c.id::text)) % 6) WHERE c.channel_type = 'VOICE' AND c.state = 'ACTIVE') s;
INSERT INTO media.media_sessions (id, context_type, context_id, community_id, generation, provider_room_name, state, user_limit, opened_at,
    last_empty_at, closed_at, close_reason, created_at, updated_at, active_since)
  SELECT id, 'COMMUNITY_VOICE', channel_id, community_id, gen, 'v-' || channel_id || '-' || gen, 'CLOSED', 25, at, at + len, at + len, 'EMPTY', at, at + len, at FROM vs
ON CONFLICT DO NOTHING;
CREATE TEMP TABLE vp ON COMMIT DROP AS
  SELECT vs.id AS session_id, vs.channel_id, vs.at + vs.len * 0.3 * random() AS joined, vs.at + vs.len * (0.5 + 0.5 * random()) AS gone, p.user_id
  FROM vs JOIN media.media_sessions ms ON ms.id = vs.id,
  LATERAL (SELECT cm.user_id FROM community.community_memberships cm WHERE cm.community_id = vs.community_id AND cm.status = 'ACTIVE'
             AND cm.joined_at < vs.at ORDER BY hashtext(cm.user_id::text || vs.id::text) LIMIT vs.want) p;
INSERT INTO media.media_participants (id, session_id, user_id, lease_fence, provider_identity, state, can_speak, self_mute, idempotency_key,
    joined_at, left_at, leave_reason, created_at, updated_at)
  SELECT pg_temp.u7(joined), session_id, user_id, f, 'u:' || user_id || ':f:' || f, 'LEFT', true, random() < 0.3, gen_random_uuid(),
         joined, gone, (ARRAY['DISCONNECTED','LEFT_BY_USER'])[1 + floor(random() * 2)::int], joined, gone
  FROM (SELECT vp.*, coalesce((SELECT max(x.lease_fence) FROM media.media_participants x WHERE x.user_id = vp.user_id), 0)
                  + row_number() OVER (PARTITION BY user_id ORDER BY joined) AS f FROM vp) q
ON CONFLICT DO NOTHING;
-- The next real lease must be newer than the history.
INSERT INTO media.media_user_leases (user_id, fence) SELECT user_id, max(lease_fence) FROM media.media_participants GROUP BY user_id
ON CONFLICT (user_id) DO UPDATE SET fence = greatest(media.media_user_leases.fence, excluded.fence);

-- Reports: messages that read as spam, reported by other members.
INSERT INTO messaging.message_reports (id, community_id, channel_id, message_id, reporter_id, reason, state, resolved_by, resolved_at, created_at, updated_at)
  SELECT pg_temp.u7(q.at), q.community_id, q.channel_id, q.id, q.reporter, 'SPAM', q.st,
         CASE WHEN q.st <> 'OPEN' THEN q.owner_user_id END, CASE WHEN q.st <> 'OPEN' THEN q.at + interval '4 hours' * random() END, q.at, q.at
  FROM (SELECT m.*, c.owner_user_id, m.created_at + interval '20 minutes' * random() AS at,
               (ARRAY['ACTIONED','ACTIONED','OPEN','DISMISSED'])[1 + floor(random() * 4)::int] AS st,
               (SELECT x.author_user_id FROM messaging.messages x WHERE x.channel_id = m.channel_id AND x.channel_seq > m.channel_seq
                  AND x.author_user_id <> m.author_user_id ORDER BY x.channel_seq LIMIT 1) AS reporter
        FROM messaging.messages m JOIN community.communities c ON c.id = m.community_id
        WHERE m.status = 'ACTIVE' AND m.body_text ~ '^(Tuyển CTV làm|Chúc mừng! Số của|Kèo (tài chính|đầu tư)|WORK FROM HOME|You''ve been selected)') q
  WHERE q.reporter IS NOT NULL
ON CONFLICT DO NOTHING;
COMMIT;
