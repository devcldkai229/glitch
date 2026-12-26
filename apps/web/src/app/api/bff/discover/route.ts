import { buildDiscover, type PublicChannelWire, type PulseWire } from "@/lib/discovery/discover-shape";
import { blockedIds, qs } from "@/lib/discovery/server";
import { COLLECTION_RULES, type CardWire, type DiscussionWire, type OccupancyWire } from "@/lib/discovery/shape";
import { privateJson, requireToken } from "@/lib/bff/session";
import { part, upstreamJson, type Part } from "@/lib/bff/upstream";

type Items<T> = { items: T[] };
const empty = <T,>(): Promise<Part<Items<T>>> => Promise.resolve({ ok: true, data: { items: [] } });

function chunks<T>(xs: T[], n: number): T[][] {
  const out: T[][] = [];
  for (let i = 0; i < xs.length; i += n) out.push(xs.slice(i, i + n));
  return out;
}

/**
 * GET /api/bff/discover — the Discover hub (GL-ADR-033). Phase 1 runs every
 * independent read in parallel (scores, pulse, live rooms, discussions,
 * languages, rule-based collections); phase 2 only resolves the cards and
 * channel names phase 1 pointed at. Every read is precomputed by the
 * Community discovery scorer; nothing here scans messages.
 */
export async function GET(): Promise<Response> {
  const auth = await requireToken();
  if ("response" in auth) return auth.response;
  const { token } = auth;
  const t = { token, timeoutMs: 4_000 };
  const cards = (q: Record<string, string | number | undefined>) =>
    part(upstreamJson<Items<CardWire>>("community", `/v1/discovery/communities${qs(q)}`, t));

  const [interests, mine, blocks, featured, pulse, discussions, rising, gems, newest, languages, live, ...collections] = await Promise.all([
    part(upstreamJson<{ topic_keys?: string[] }>("identity", "/me/interests", t)),
    part(upstreamJson<Items<{ id: string }>>("community", "/v1/me/communities", t)),
    part(blockedIds(token, 3_000)),
    cards({ sort: "trending", limit: 24 }),
    part(upstreamJson<Items<PulseWire>>("community", "/v1/discovery/pulse", t)),
    part(upstreamJson<Items<DiscussionWire>>("community", "/v1/discovery/discussions?limit=24", t)),
    cards({ sort: "rising", limit: 12 }),
    cards({ sort: "gems", limit: 12 }),
    cards({ sort: "new", limit: 12 }),
    part(upstreamJson<Items<{ language: string; communities: number }>>("community", "/v1/discovery/languages", t)),
    part(upstreamJson<Items<OccupancyWire>>("media", "/v1/voice/live?limit=24", t)),
    ...COLLECTION_RULES.map((r) => cards({ topic: r.topic, lang: r.language, sort: r.sort, limit: 8 })),
  ]);
  if (!mine.ok && mine.status === 401) return privateJson({ error: "unauthorized", message: "Sign in required" }, 401);

  const topics = interests.ok ? (interests.data.topic_keys ?? []).join(",") : "";
  const liveCommunityIds = [...new Set(live.ok ? live.data.items.map((o) => o.community_id) : [])].slice(0, 50);
  const pulseIds = [...new Set(pulse.ok ? pulse.data.items.flatMap((p) => p.top_community_ids ?? []) : [])];
  const langs = (languages.ok ? languages.data.items : []).filter((l) => l.language !== "mul" && l.communities >= 3).slice(0, 6);

  const [forYou, liveCards, liveChannels, pulseCards, shelves] = await Promise.all([
    topics ? cards({ sort: "trending", topic: topics, limit: 36 }) : cards({ sort: "members", limit: 36 }),
    liveCommunityIds.length ? cards({ ids: liveCommunityIds.join(","), limit: 48 }) : empty<CardWire>(),
    liveCommunityIds.length
      ? part(upstreamJson<Items<PublicChannelWire>>("community", "/v1/discovery/channels", { ...t, method: "POST", body: { community_ids: liveCommunityIds } }))
      : empty<PublicChannelWire>(),
    Promise.all(chunks(pulseIds, 48).map((ids) => cards({ ids: ids.join(","), limit: 48 }))),
    Promise.all(langs.map(async (l) => ({ language: l.language, part: await cards({ lang: l.language, sort: "trending", limit: 8 }) }))),
  ]);

  return privateJson(
    buildDiscover({
      interests,
      joined: new Set(mine.ok ? mine.data.items.map((c) => c.id) : []),
      blocked: blocks.ok ? blocks.data : new Set(),
      featured, forYou, live, liveCards, liveChannels, pulse, pulseCards, discussions, rising, gems, newest,
      languages, languageShelves: shelves,
      collections: COLLECTION_RULES.map((r, i) => ({ key: r.key, part: collections[i] })),
    }),
  );
}
