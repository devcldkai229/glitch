import { test } from "node:test";
import assert from "node:assert/strict";
import { goalPercent } from "./goal.ts";

test("no parts is 0 %", () => {
  assert.equal(goalPercent({ target_coins: null, progress_coins: 0, items: [] }), 0);
});

test("coins only", () => {
  assert.equal(goalPercent({ target_coins: 200, progress_coins: 50, items: [] }), 25);
});

test("each part is capped, then averaged", () => {
  assert.equal(goalPercent({ target_coins: 100, progress_coins: 500, items: [{ quantity: 10, progress: 0 }] }), 50);
});

test("gift parts with zero quantity are ignored", () => {
  assert.equal(goalPercent({ target_coins: null, progress_coins: 0, items: [{ quantity: 0, progress: 3 }, { quantity: 4, progress: 1 }] }), 25);
});
