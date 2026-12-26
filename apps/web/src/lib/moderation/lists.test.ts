// Run: cd apps/web && node --test --experimental-strip-types src/lib/moderation/lists.test.ts
import assert from "node:assert/strict";
import { test } from "node:test";

import { parseList, sameList } from "./lists.ts";

test("one entry per line or comma, trimmed, without blanks or repeats", () => {
  assert.deepEqual(parseList(" mua acc \nbán acc, bad.example\n\n,mua acc"), ["mua acc", "bán acc", "bad.example"]);
  assert.deepEqual(parseList("  \n , "), []);
});

test("lists compare in order", () => {
  assert.ok(sameList(["a", "b"], ["a", "b"]));
  assert.ok(!sameList(["a", "b"], ["b", "a"]));
  assert.ok(!sameList(["a"], ["a", "b"]));
});
