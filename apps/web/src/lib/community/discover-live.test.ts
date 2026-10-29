/**
 * Run: node --test --experimental-strip-types src/lib/community/discover-live.test.ts
 */
import assert from "node:assert/strict";
import { describe, it } from "node:test";
import { discoverItemToWorld } from "./discover-live.ts";

describe("discoverItemToWorld", () => {
  it("maps discover wire row to CommunityWorld card shape", () => {
    const world = discoverItemToWorld({
      id: "c1",
      slug: "signal-lab",
      name: "Signal Lab",
      member_count: 42,
      created_at: "2026-01-01T00:00:00.000Z",
      icon_object_key: null,
    });
    assert.equal(world.id, "c1");
    assert.equal(world.slug, "signal-lab");
    assert.equal(world.name, "Signal Lab");
    assert.equal(world.memberCount, 42);
    assert.equal(world.visibility, "PUBLIC");
    assert.equal(world.joinPolicy, "OPEN");
    assert.ok(world.lettermark.length >= 1);
  });
});
