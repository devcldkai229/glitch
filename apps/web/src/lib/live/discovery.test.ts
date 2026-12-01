import assert from "node:assert/strict";
import { describe, it } from "node:test";

import { featured, inCategory, liveFor, rank, sections, topicArt, type DiscoverContext, type DiscoverLive } from "./discovery.ts";

const NOW = Date.parse("2026-12-01T12:00:00Z");
const mk = (id: string, over: Partial<DiscoverLive> = {}): DiscoverLive => ({
  id,
  host_user_id: `h-${id}`,
  origin_type: "PERSONAL",
  community_id: null,
  title: id,
  orientation: "PORTRAIT",
  topic_key: null,
  viewers: 0,
  live_at: "2026-12-01T11:00:00Z",
  ...over,
});
const ctx = (over: Partial<DiscoverContext> = {}): DiscoverContext => ({ interests: [], following: new Set(), now: NOW, ...over });

describe("live discovery", () => {
  it("ranks interests and follows above raw popularity, ties stable", () => {
    const items = [mk("pop", { viewers: 200 }), mk("rpg", { topic_key: "gaming.rpg", viewers: 3 }), mk("fol", { viewers: 1 })];
    const c = ctx({ interests: ["gaming.rpg"], following: new Set(["h-fol"]) });
    // pop: 2·ln(201) ≈ 10.6; rpg: 2·ln(4) + 3 ≈ 5.8; fol: 2·ln(2) + 4 ≈ 5.4
    assert.deepEqual(rank(items, c).map((b) => b.id), ["pop", "rpg", "fol"]);
    // Without the interest, the follow wins over the topic.
    assert.deepEqual(rank(items, ctx({ following: new Set(["h-fol"]) })).map((b) => b.id), ["pop", "fol", "rpg"]);
    assert.deepEqual(rank([mk("b"), mk("a")], ctx()).map((b) => b.id), ["a", "b"]);
  });

  it("categories follow the taxonomy", () => {
    const c = ctx({ following: new Set(["h-x"]) });
    assert.ok(inCategory(mk("g", { topic_key: "gaming.esports" }), "gaming", c));
    assert.ok(!inCategory(mk("g", { topic_key: "gamingx" }), "gaming", c));
    assert.ok(inCategory(mk("t"), "chatting", c));
    assert.ok(inCategory(mk("m", { topic_key: "entertainment.music" }), "music", c));
    assert.ok(inCategory(mk("c", { origin_type: "COMMUNITY", community_id: "k" }), "community", c));
    assert.ok(inCategory(mk("x"), "following", c));
  });

  it("sections leave out empty ones and keep their own layouts", () => {
    const items = [mk("a", { topic_key: "gaming.pc", viewers: 10 }), mk("b", { viewers: 1 })];
    const s = sections(items, ctx());
    const ids = s.map((x) => x.id);
    assert.ok(ids.includes("trending") && ids.includes("gaming"));
    assert.ok(!ids.includes("following") && !ids.includes("community"));
    assert.equal(s.find((x) => x.id === "trending")?.layout, "editorial");
    assert.equal(featured(items, ctx(), 1).length, 1);
    assert.deepEqual(sections([], ctx()), []);
  });

  it("formats live duration and picks topic art", () => {
    assert.equal(liveFor("2026-12-01T11:59:05Z", NOW), "0:55");
    assert.equal(liveFor("2026-12-01T10:57:57Z", NOW), "1:02:03");
    assert.equal(liveFor(null, NOW), "");
    assert.equal(topicArt("gaming.rpg"), "/topics/gaming.rpg.webp");
    assert.equal(topicArt("design"), "/topics/design.digital-art.webp");
    assert.equal(topicArt("../x"), "/topics/entertainment.podcasts.webp");
    assert.equal(topicArt(null), "/topics/entertainment.podcasts.webp");
  });
});
