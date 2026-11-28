import assert from "node:assert/strict";
import { test } from "node:test";

import { excludeJoined, matchesIntent, section, toCard, toDiscussions, toLiveRooms, topicCategory, uniqueCards } from "./shape.ts";

const wire = (id: string, extra: Record<string, unknown> = {}) => ({
  id, slug: id, name: `C ${id}`, member_count: 10, created_at: "2026-11-01T00:00:00Z", topic_keys: ["tech.ai"], ...extra,
});

test("cards: asset urls only with a version, stats default to null (never 0)", () => {
  const c = toCard(wire("a", { banner_v: "abc123", join_policy: "OPEN" }));
  assert.equal(c.bannerUrl, "/api/community-assets/a/banner?v=abc123");
  assert.equal(c.iconUrl, null);
  assert.equal(c.joinPolicy, "OPEN");
  assert.deepEqual(c.stats, { authors7d: null, messages7d: null, growthPct: null });
  assert.equal(toCard(wire("b", { join_policy: "WEIRD" })).joinPolicy, null);
});

test("sections are omitted when empty; joined communities excluded", () => {
  assert.equal(section([]), undefined);
  assert.equal(section([1, 2], 3), undefined);
  assert.deepEqual(section([1, 2, 3], 3), [1, 2, 3]);
  const cards = ["a", "b", "c"].map((id) => toCard(wire(id)));
  assert.deepEqual(excludeJoined(cards, new Set(["b"]), 5).map((c) => c.id), ["a", "c"]);
  assert.deepEqual(uniqueCards(cards, [cards[0]]).length, 3);
});

test("discussions from blocked authors are dropped", () => {
  const d = toDiscussions(
    [
      { thread_id: "t1", community_id: "c", channel_id: "ch", name: "A", reply_count: 3, last_activity_at: "x", community_slug: "c", community_name: "C", created_by: "u1" },
      { thread_id: "t2", community_id: "c", channel_id: "ch", name: "B", reply_count: 1, last_activity_at: "x", community_slug: "c", community_name: "C", created_by: "u2" },
    ],
    new Set(["u2"]),
  );
  assert.deepEqual(d.map((x) => x.threadId), ["t1"]);
});

test("live rooms need a card, a channel name and someone inside", () => {
  const card = toCard(wire("c1"));
  const rooms = toLiveRooms(
    [
      { channel_id: "v1", community_id: "c1", participants: 3, cameras: 1, screens: 0, user_limit: 25, full: false, active_since: "t" },
      { channel_id: "v2", community_id: "c1", participants: 2, cameras: 0, screens: 0, user_limit: 25, full: false, active_since: "t" },
      { channel_id: "v3", community_id: "zz", participants: 2, cameras: 0, screens: 0, user_limit: 25, full: false, active_since: "t" },
    ],
    new Map([["c1", card]]),
    new Map([["v1", "Lounge"]]),
    () => true,
  );
  assert.deepEqual(rooms.map((r) => r.channelId), ["v1"]);
  assert.equal(rooms[0].member, true);
});

test("intents map to topic groups", () => {
  assert.equal(topicCategory("tech.ai"), "technology");
  assert.equal(topicCategory("entertainment.music"), "entertainment");
  assert.ok(matchesIntent("coding", ["tech.programming"], "vi"));
  assert.ok(!matchesIntent("coding", ["lifestyle.food"], "vi"));
  assert.ok(matchesIntent("language", [], "mul"));
  assert.ok(matchesIntent("chill", ["entertainment.music"], null));
  assert.ok(!matchesIntent("nope", ["tech.ai"], null));
});
