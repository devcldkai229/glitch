import assert from "node:assert/strict";
import { test } from "node:test";

import { buildDiscover, buildTopic, type DiscoverParts } from "./discover-shape.ts";

const w = (id: string, extra: Record<string, unknown> = {}) => ({ id, slug: id, name: id, member_count: 3, created_at: "x", topic_keys: ["tech.ai"], ...extra });
const ok = <T,>(items: T[]) => ({ ok: true as const, data: { items } });
const fail = { ok: false as const, status: 502, code: "upstream_unavailable" };

const base = (): DiscoverParts => ({
  interests: { ok: true, data: { topic_keys: ["tech.ai"] } },
  joined: new Set(["j1"]),
  blocked: new Set(["bad"]),
  featured: ok([w("f1"), w("f2", { banner_v: "b" })]),
  pulse: ok([]),
  discussions: ok([]),
  rising: ok([]),
  gems: ok([]),
  newest: ok([w("n1")]),
  languages: ok([]),
  collections: [],
});

test("featured prefers real banners; for-you skips joined and featured", () => {
  const out = buildDiscover({ ...base(), forYou: ok([w("f2"), w("j1"), w("y1")]) });
  assert.deepEqual(out.featured?.map((c) => c.id), ["f2", "f1"]);
  assert.deepEqual(out.forYou?.map((c) => c.id), ["y1"]);
  assert.equal(out.rising, undefined);
});

test("collections and language shelves need 3 real communities", () => {
  const out = buildDiscover({
    ...base(),
    collections: [{ key: "a", part: ok([w("1"), w("2")]) }, { key: "b", part: ok([w("1"), w("2"), w("3")]) }],
    languages: ok([{ language: "vi", communities: 9 }]),
    languageShelves: [{ language: "vi", part: ok([w("1"), w("2"), w("3")]) }, { language: "en", part: ok([w("1")]) }],
  });
  assert.deepEqual(out.collections?.map((c) => c.key), ["b"]);
  assert.deepEqual(out.languages?.map((l) => [l.language, l.communities]), [["vi", 9]]);
});

test("a failed source is reported once and only hides its section", () => {
  const out = buildDiscover({ ...base(), live: fail, liveChannels: fail, rising: fail });
  assert.deepEqual(out.degraded, ["live", "rising"]);
  assert.equal(out.newest?.length, 1);
});

test("live rooms need public channel names; member flag from joined", () => {
  const out = buildDiscover({
    ...base(),
    live: ok([
      { channel_id: "v1", community_id: "j1", participants: 2, cameras: 0, screens: 1, user_limit: 25, full: false, active_since: "t" },
      { channel_id: "v2", community_id: "o1", participants: 5, cameras: 0, screens: 0, user_limit: 25, full: false, active_since: "t" },
    ]),
    liveCards: ok([w("j1"), w("o1")]),
    liveChannels: ok([{ id: "v1", community_id: "j1", name: "Lounge", channel_type: "VOICE" }]),
  });
  assert.deepEqual(out.live?.map((r) => [r.channelId, r.member]), [["v1", true]]);
});

test("topic world: related topics from the same category, languages counted", () => {
  const out = buildTopic({
    topicKey: "tech.ai",
    joined: new Set(),
    blocked: new Set(),
    pulse: ok([
      { topic_key: "tech.ai", category: "technology", communities: 4, active_communities_24h: 1, activity_24h: 3, activity_7d: 9, spark: [], top_community_ids: ["a"] },
      { topic_key: "tech.cloud-devops", category: "technology", communities: 2, active_communities_24h: 0, activity_24h: 0, activity_7d: 1, spark: [] },
      { topic_key: "tech", category: "technology", communities: 9, active_communities_24h: 0, activity_24h: 0, activity_7d: 50, spark: [] },
      { topic_key: "gaming.pc", category: "gaming", communities: 2, active_communities_24h: 0, activity_24h: 0, activity_7d: 5, spark: [] },
    ]),
    trending: ok([w("a")]),
    rising: ok([]),
    newest: ok([]),
    all: ok([w("a", { primary_language: "vi" }), w("b", { primary_language: "vi" }), w("c", { primary_language: "en" })]),
    discussions: ok([]),
  });
  assert.equal(out.pulse?.spark.length, 24);
  assert.deepEqual(out.pulse?.top.map((c) => c.id), ["a"]);
  assert.deepEqual(out.related, ["tech.cloud-devops"]);
  assert.deepEqual(out.languages, [{ language: "vi", communities: 2 }, { language: "en", communities: 1 }]);
});
