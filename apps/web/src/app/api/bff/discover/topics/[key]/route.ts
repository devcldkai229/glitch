import { buildTopic, type PublicChannelWire, type PulseWire } from "@/lib/discovery/discover-shape";
import { blockedIds, qs } from "@/lib/discovery/server";
import type { CardWire, DiscussionWire, OccupancyWire } from "@/lib/discovery/shape";
import { privateJson, requireToken } from "@/lib/bff/session";
import { part, upstreamJson, type Part } from "@/lib/bff/upstream";

type Items<T> = { items: T[] };
type RouteCtx = { params: Promise<{ key: string }> };

const TOPIC_KEY = /^[a-z]+(\.[a-z0-9-]+)?$/;

/** GET /api/bff/discover/topics/{key} — one Topic World (GL-ADR-033). */
export async function GET(_req: Request, ctx: RouteCtx): Promise<Response> {
  const auth = await requireToken();
  if ("response" in auth) return auth.response;
  const { token } = auth;
  const { key } = await ctx.params;
  if (!TOPIC_KEY.test(key) || key.length > 64) return privateJson({ error: "invalid_input", message: "Unknown topic" }, 400);
  const t = { token, timeoutMs: 4_000 };
  const cards = (q: Record<string, string | number | undefined>) =>
    part(upstreamJson<Items<CardWire>>("community", `/v1/discovery/communities${qs({ topic: key, ...q })}`, t));

  const [mine, blocks, pulse, trending, rising, newest, all, discussions, live] = await Promise.all([
    part(upstreamJson<Items<{ id: string }>>("community", "/v1/me/communities", t)),
    part(blockedIds(token, 3_000)),
    part(upstreamJson<Items<PulseWire>>("community", "/v1/discovery/pulse", t)),
    cards({ sort: "trending", limit: 12 }),
    cards({ sort: "rising", limit: 8 }),
    cards({ sort: "new", limit: 8 }),
    cards({ sort: "members", limit: 48 }),
    part(upstreamJson<Items<DiscussionWire>>("community", `/v1/discovery/discussions${qs({ topic: key, limit: 20 })}`, t)),
    part(upstreamJson<Items<OccupancyWire>>("media", "/v1/voice/live?limit=48", t)),
  ]);
  if (!mine.ok && mine.status === 401) return privateJson({ error: "unauthorized", message: "Sign in required" }, 401);

  // Channel names only for live rooms whose community belongs to this topic.
  const topicIds = new Set((all.ok ? all.data.items : []).map((c) => c.id));
  const liveIds = [...new Set((live.ok ? live.data.items : []).map((o) => o.community_id).filter((id) => topicIds.has(id)))].slice(0, 50);
  const liveChannels: Part<Items<PublicChannelWire>> = liveIds.length
    ? await part(upstreamJson<Items<PublicChannelWire>>("community", "/v1/discovery/channels", { ...t, method: "POST", body: { community_ids: liveIds } }))
    : { ok: true, data: { items: [] } };

  return privateJson(
    buildTopic({
      topicKey: key,
      joined: new Set(mine.ok ? mine.data.items.map((c) => c.id) : []),
      blocked: blocks.ok ? blocks.data : new Set(),
      pulse, trending, rising, newest, all, discussions, live, liveChannels,
    }),
  );
}
