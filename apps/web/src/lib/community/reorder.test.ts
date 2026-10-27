/**
 * Run: node --test --experimental-strip-types src/lib/community/reorder.test.ts
 */
import assert from "node:assert/strict";
import { describe, it } from "node:test";

import { moveRelative, moveStep } from "./reorder.ts";

const sample = [
  { id: "a", position: 1024, version: 1 },
  { id: "b", position: 2048, version: 1 },
  { id: "c", position: 3072, version: 1 },
];

describe("moveRelative", () => {
  it("moves before_id", () => {
    const out = moveRelative(sample, "c", {
      beforeId: "a",
      expectedVersion: 1,
    });
    assert.equal(out.ok, true);
    if (!out.ok) return;
    assert.deepEqual(
      out.items.map((i) => i.id),
      ["c", "a", "b"],
    );
    assert.equal(out.items.find((i) => i.id === "c")?.version, 2);
  });

  it("rejects version conflict", () => {
    const out = moveRelative(sample, "a", {
      afterId: "b",
      expectedVersion: 99,
    });
    assert.equal(out.ok, false);
    if (!out.ok) assert.equal(out.conflict, true);
  });
});

describe("moveStep", () => {
  it("moves up", () => {
    const out = moveStep(sample, "b", "up", 1);
    assert.equal(out.ok, true);
    if (!out.ok) return;
    assert.equal(out.items[0]?.id, "b");
  });
});
