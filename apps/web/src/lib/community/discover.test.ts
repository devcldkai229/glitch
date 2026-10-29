/**
 * Run: node --test --experimental-strip-types src/lib/community/discover.test.ts
 */
import assert from "node:assert/strict";
import { describe, it } from "node:test";

import { COMMUNITY_WORLDS } from "../../data/community/fixtures.ts";
import { featuredCommunities, filterCommunities } from "./discover.ts";

describe("filterCommunities", () => {
  it("filters by query and category", () => {
    const byName = filterCommunities(COMMUNITY_WORLDS, {
      query: "orbit",
      category: "all",
      topicKey: null,
    });
    assert.equal(byName.length, 1);
    assert.equal(byName[0]?.slug, "orbit-ai");

    const gaming = filterCommunities(COMMUNITY_WORLDS, {
      query: "",
      category: "gaming",
      topicKey: null,
    });
    assert.ok(gaming.every((c) => c.topicCategory === "gaming"));
  });
});

describe("featuredCommunities", () => {
  it("returns featured worlds", () => {
    const featured = featuredCommunities(COMMUNITY_WORLDS);
    assert.ok(featured.length >= 1);
    assert.ok(featured.every((c) => c.featured));
  });
});
