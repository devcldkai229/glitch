import { strict as assert } from "node:assert";
import { test } from "node:test";
import { frameOrigin, sheetSize, tint } from "./sprite-frame.ts";

const sheet = { w: 40, h: 20, pivot: [20, 10] as [number, number], loop: true, frames: [[0, 0, 100], [40, 0, 50], [0, 20, 50]] as [number, number, number][] };

test("sheetSize covers every frame", () => {
  assert.deepEqual(sheetSize(sheet), { width: 80, height: 40 });
});

test("frameOrigin clamps the index", () => {
  assert.deepEqual(frameOrigin(sheet, 1), { x: 40, y: 0 });
  assert.deepEqual(frameOrigin(sheet, 9), { x: 0, y: 20 });
  assert.deepEqual(frameOrigin({ ...sheet, frames: [] }, 0), { x: 0, y: 0 });
});

test("tint", () => {
  assert.equal(tint("#ff8000", 0.5), "rgba(255, 128, 0, 0.5)");
  assert.equal(tint("red", 0.5), null);
  assert.equal(tint(undefined, 1), null);
});
