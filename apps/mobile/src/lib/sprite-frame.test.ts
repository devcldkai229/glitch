import { strict as assert } from "node:assert";
import { test } from "node:test";
import { frameAt, frameDurations, frameOrigin, sheetSize, tint } from "./sprite-frame.ts";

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

test("frameAt loops and holds one-shots on the last frame", () => {
  const d = frameDurations(sheet); // 100, 50, 50
  assert.deepEqual(frameAt(d, 0, true), { index: 0, done: false });
  assert.deepEqual(frameAt(d, 120, true), { index: 1, done: false });
  assert.deepEqual(frameAt(d, 210, true), { index: 0, done: false });
  assert.deepEqual(frameAt(d, 199, false), { index: 2, done: false });
  assert.deepEqual(frameAt(d, 200, false), { index: 2, done: true });
  assert.deepEqual(frameAt([], 5, true), { index: 0, done: true });
});

test("frameDurations gives missing durations a default", () => {
  assert.deepEqual(frameDurations({ ...sheet, frames: [[0, 0, 0], [0, 0, 4]] }), [100, 16]);
});
