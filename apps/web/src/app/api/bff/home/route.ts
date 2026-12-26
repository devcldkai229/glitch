import { buildHome, homeChannels, homeProfileIds, type FeedWire, type FriendWire, type HomeIndexWire, type PresenceWire, type ReadStateWire, type RosterWire } from "@/lib/discovery/home-shape";
import { blockedIds, profilesFor, qs } from "@/lib/discovery/server";
import type { CardWire, DiscussionWire, OccupancyWire } from "@/lib/discovery/shape";
import { privateJson, requireToken } from "@/lib/bff/session";
import { part, upstreamJson, type Part } from "@/lib/bff/upstream";
import { log } from "@/lib/log";

const skip = <T,>(): Promise<Part<T>> => Promise.resolve({ ok: true, data: { items: [] } as T });

/**
 * GET /api/bff/home — the personal Home (GL-ADR-033). Phase 1 learns who the
 * viewer is (interests, communities + viewable channels, friends, blocks);
 * phase 2 fans out in parallel to Messaging (unread, announcements, images,
 * threads), Media (live rooms) and Community discovery. Each part has its own
 * timeout; a failure removes only its sections (`degraded`). Nothing scans
 * messages: every upstream read is an indexed per-channel lookup.
 */
export async function GET(): Promise<Response> {
  const auth = await requireToken();
  if ("response" in auth) return auth.response;
  const { token } = auth;
  const t = { token, timeoutMs: 4_000 };

  const [interests, index, friends, blocks] = await Promise.all([
    part(upstreamJson<{ topic_keys?: string[] }>("identity", "/me/interests", t)),
    part(upstreamJson<HomeIndexWire>("community", "/v1/me/home-index", t)),
    part(upstreamJson<FriendWire>("identity", "/me/friends?status=accepted&limit=100", t)),
    part(blockedIds(token, 3_000)),
  ]);
  if (!index.ok && index.status === 401) return privateJson({ error: "unauthorized", message: "Sign in required" }, 401);

  const topics = interests.ok ? (interests.data.topic_keys ?? []).join(",") : "";
  const ch = homeChannels(index.ok ? index.data : { items: [] });
  const textIds = ch.text.slice(0, 300);
  const allIds = [...ch.text, ...ch.announcement, ...ch.voice].slice(0, 500);
  const friendIds = friends.ok ? friends.data.items.map((f) => f.user.id).slice(0, 100) : [];

  const occupancyP = ch.voice.length
    ? part(upstreamJson<{ items: OccupancyWire[] }>("media", "/v1/voice/occupancy", { ...t, method: "POST", body: { channel_ids: ch.voice.slice(0, 200) } }))
    : skip<{ items: OccupancyWire[] }>();
  // Rosters only for rooms with someone inside (friends in rooms), chained on occupancy.
  const rostersP = occupancyP.then((occ) => {
    const ids = occ.ok ? occ.data.items.map((o) => o.channel_id).slice(0, 50) : [];
    return ids.length && friendIds.length
      ? part(upstreamJson<RosterWire>("media", "/v1/voice/rosters", { ...t, method: "POST", body: { channel_ids: ids } }))
      : skip<RosterWire>();
  });

  const [readStates, announcements, feed, occupancy, rosters, presence, recommended, spotlight, trending] = await Promise.all([
    allIds.length
      ? part(upstreamJson<ReadStateWire>("messaging", "/v1/read-states/query", { ...t, method: "POST", body: { channel_ids: allIds } }))
      : skip<ReadStateWire>(),
    ch.announcement.length
      ? part(upstreamJson<FeedWire>("messaging", "/v1/feed/channels", {
          ...t, method: "POST", body: { channel_ids: ch.announcement.slice(0, 300), kinds: ["latest"], per_channel: 2, since_days: 14 },
        }))
      : skip<FeedWire>(),
    textIds.length
      ? part(upstreamJson<FeedWire>("messaging", "/v1/feed/channels", {
          ...t, method: "POST", body: { channel_ids: textIds, kinds: ["media", "threads"], per_channel: 3, since_days: 14 },
        }))
      : skip<FeedWire>(),
    occupancyP,
    rostersP,
    friendIds.length
      ? part(upstreamJson<PresenceWire>("realtime", "/v1/presence/query", { ...t, method: "POST", body: { user_ids: friendIds } }))
      : skip<PresenceWire>(),
    part(upstreamJson<{ items: CardWire[] }>("community", `/v1/discovery/communities${qs({ sort: "trending", topic: topics, limit: 36 })}`, t)),
    part(upstreamJson<{ items: CardWire[] }>("community", `/v1/discovery/communities${qs({ sort: "trending", limit: 24 })}`, t)),
    part(upstreamJson<{ items: DiscussionWire[] }>("community", `/v1/discovery/discussions${qs({ topic: topics, limit: 24 })}`, t)),
  ]);

  for (const [name, r] of Object.entries({ readStates, announcements, feed, occupancy, rosters, presence, recommended, spotlight, trending })) {
    if (!r.ok) log.warn("bff/home: part failed", { part: name, status: r.status, code: r.code });
  }
  const profiles = await profilesFor(homeProfileIds({ announcements, feed }));
  return privateJson(
    buildHome({
      interests, index, friends, blocked: blocks.ok ? blocks.data : new Set(), readStates, announcements, feed,
      occupancy, rosters, presence, recommended, spotlight, trending, profiles,
    }),
  );
}
