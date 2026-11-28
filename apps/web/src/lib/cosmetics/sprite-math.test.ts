import assert from "node:assert/strict";
import { test } from "node:test";

import { assetBase, frameAt, pivotTranslate, pixelScale, placement, staticFrame, type Sheet } from "./sprite-math.ts";

const sheet: Sheet = { w: 40, h: 20, pivot: [20, 10], loop: true, frames: [[0, 0, 100], [40, 0, 50], [80, 0, 50]] };

test("asset keys map to bundled folders only", () => {
  assert.equal(assetBase("pvfx/holy/halo-crown"), "/cosmetics/pvfx/holy/halo-crown");
  assert.equal(assetBase("pvfx/scifi/energy-shield@void"), "/cosmetics/pvfx/scifi/energy-shield--void");
  assert.equal(assetBase("https://evil.example/x.png"), null);
  assert.equal(assetBase("pvfx/../../etc"), null);
  assert.equal(assetBase("asset/01a2b3c4-0000-7000-8000-000000000001"), "/api/cosmetics/assets/01a2b3c4-0000-7000-8000-000000000001");
  assert.equal(assetBase("asset/../../api/x"), null);
  assert.equal(assetBase("asset/01A2B3C4-0000-7000-8000-000000000001"), null);
});

test("frames follow per-frame durations; loops wrap, one-shots finish", () => {
  assert.deepEqual(frameAt(sheet, 0, true), { index: 0, done: false });
  assert.deepEqual(frameAt(sheet, 120, true), { index: 1, done: false });
  assert.deepEqual(frameAt(sheet, 210, true), { index: 0, done: false });
  assert.deepEqual(frameAt(sheet, 199, false), { index: 2, done: false });
  assert.deepEqual(frameAt(sheet, 200, false), { index: 2, done: true });
});

test("static frame and integer pixel scale", () => {
  assert.equal(staticFrame(sheet), 0);
  assert.equal(staticFrame({ ...sheet, loop: false }), 1);
  assert.equal(pixelScale(sheet, 120), 3);
  assert.equal(pixelScale(sheet, 50), 1);
  assert.equal(pixelScale(sheet, 20), 0.5);
});

test("placement anchors and clamps offsets", () => {
  assert.deepEqual(placement(undefined, undefined), { left: 50, top: 50 });
  assert.deepEqual(placement("bottom", [0.25, -0.1]), { left: 75, top: 90 });
  assert.deepEqual(placement("left", [2, Number.NaN]), { left: 150, top: 50 });
});

test("pivotTranslate lands the impact point on the placement point", () => {
  assert.equal(pivotTranslate({ w: 96, h: 128, pivot: [38, 118] }, 2), "translate(-76px, -236px)");
});
