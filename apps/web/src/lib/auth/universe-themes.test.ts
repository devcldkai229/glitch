import assert from "node:assert/strict";
import { describe, it } from "node:test";

import { UNIVERSE, UNIVERSE_THEMES, isUniverseTheme, particleField, seasonalTheme } from "./universe-themes.ts";

describe("seasonalTheme", () => {
  it("follows the season", () => {
    const at = (m: number) => seasonalTheme(new Date(Date.UTC(2026, m, 15)));
    assert.deepEqual(
      Array.from({ length: 12 }, (_, m) => at(m)),
      ["celestial", "celestial", "sakura", "sakura", "ocean", "ocean", "ocean", "cyberpunk", "cozy", "cozy", "fantasy", "celestial"],
    );
  });
  it("a collection launch pins a theme; unknown pins are ignored", () => {
    assert.equal(seasonalTheme(new Date(Date.UTC(2026, 5, 1)), "fantasy"), "fantasy");
    assert.equal(seasonalTheme(new Date(Date.UTC(2026, 5, 1)), "neon"), "ocean");
    assert.equal(isUniverseTheme("sakura"), true);
    assert.equal(isUniverseTheme("<script>"), false);
  });
});

describe("UNIVERSE", () => {
  it("every theme uses shipped assets only", () => {
    for (const id of UNIVERSE_THEMES) {
      const t = UNIVERSE[id];
      assert.equal(t.id, id);
      assert.match(t.photo, /^\/topics\/[a-z.-]+\.webp$/);
      for (const s of t.sprites) assert.match(s.asset, /^pvfx\/[a-z]+\/[a-z0-9-]+(@[a-z]+)?$/);
      for (const c of t.cards) assert.match(c.topic, /^[a-z]+(\.[a-z-]+)?$/);
    }
  });
});

describe("particleField", () => {
  it("is deterministic (same on server and client) and inside the box", () => {
    const a = particleField(30, 7);
    assert.deepEqual(a, particleField(30, 7));
    assert.ok(a.every((p) => p.x >= 0 && p.x < 1 && p.y >= 0 && p.y < 1));
  });
});
