// Run: cd apps/web && node --test --experimental-strip-types src/lib/voice/left-marker.test.ts
import assert from "node:assert/strict";
import { test } from "node:test";

import { clearLeft, leftOnPurpose, markLeft } from "./left-marker.ts";

const memory = () => {
  const m = new Map<string, string>();
  return { getItem: (k: string) => m.get(k) ?? null, setItem: (k: string, v: string) => void m.set(k, v), removeItem: (k: string) => void m.delete(k) };
};

test("only the channel left on purpose needs the Join button, until the next join", () => {
  const s = memory();
  assert.equal(leftOnPurpose("a", s), false);
  markLeft("a", s);
  assert.equal(leftOnPurpose("a", s), true);
  assert.equal(leftOnPurpose("b", s), false);
  clearLeft(s);
  assert.equal(leftOnPurpose("a", s), false);
});

test("without storage nothing is remembered and nothing throws", () => {
  markLeft("a", null);
  clearLeft(null);
  assert.equal(leftOnPurpose("a", null), false);
});
