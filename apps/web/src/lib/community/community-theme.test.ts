/**
 * Run via: node --test --experimental-strip-types src/lib/community/community-theme.test.ts
 */
import assert from "node:assert/strict";
import { describe, it } from "node:test";

import { CATEGORY_ACCENT, communityTheme } from "./community-theme.ts";

describe("communityTheme", () => {
  it("uses the primary topic for category, artwork and accent", () => {
    const t = communityTheme(["gaming.rpg", "tech.ai"], "Dungeon Nights");
    assert.equal(t.category, "gaming");
    assert.equal(t.artwork, "/topics/gaming.rpg.webp");
    assert.equal(t.accent, CATEGORY_ACCENT.gaming);
    assert.deepEqual(t.topicKeys, ["gaming.rpg", "tech.ai"]);
  });

  it("drops unknown keys and falls through to the next valid one", () => {
    const t = communityTheme(["nope.unknown", "entertainment.music"], "Bass Club");
    assert.deepEqual(t.topicKeys, ["entertainment.music"]);
    assert.equal(t.category, "entertainment");
  });

  it("without topics: no artwork, a stable name-derived accent", () => {
    const a = communityTheme([], "Quiet Corner");
    const b = communityTheme(undefined, "Quiet Corner");
    assert.equal(a.artwork, null);
    assert.equal(a.category, null);
    assert.equal(a.accent, b.accent);
  });

  it("maps every category to an accent", () => {
    for (const accent of Object.values(CATEGORY_ACCENT)) assert.ok(accent);
    assert.equal(Object.keys(CATEGORY_ACCENT).length, 7);
  });
});
