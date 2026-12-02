// Run: cd apps/web && node --test --experimental-strip-types src/lib/payments/idempotency.test.ts
import assert from "node:assert/strict";
import { test } from "node:test";

import { intentKey, outcomeOf, retireKey, uuidV4, type KeyStore } from "./idempotency.ts";

function memStore(): KeyStore {
  const data = new Map<string, string>();
  return { getItem: (s) => data.get(s) ?? null, setItem: (s, v) => void data.set(s, v), removeItem: (s) => void data.delete(s) };
}

test("one key per intent, kept across calls, new for other parameters, retired after a final answer", () => {
  const s = memStore();
  let n = 0;
  const make = () => `k${++n}`;
  const a = intentKey(s, "topup", "coin-70|CARD", make);
  assert.equal(intentKey(s, "topup", "coin-70|CARD", make), a, "retry reuses the key");
  const b = intentKey(s, "topup", "coin-140|CARD", make);
  assert.notEqual(b, a, "another package is another intent");
  retireKey(s, "topup");
  assert.notEqual(intentKey(s, "topup", "coin-140|CARD", make), b, "after a final answer, a new key");
  assert.notEqual(intentKey(s, "pack:x", "p", make), intentKey(s, "pack:y", "p", make), "scopes are separate");
});

test("broken or missing storage still yields a key", () => {
  const bad: KeyStore = { getItem: () => "{", setItem: () => { throw new Error("quota"); }, removeItem: () => {} };
  assert.match(intentKey(bad, "x", "p"), /^[0-9a-f-]{36}$/);
  assert.match(intentKey(null, "x", "p"), /^[0-9a-f-]{36}$/);
});

test("uuidV4 without randomUUID is a valid v4 UUID", () => {
  const id = uuidV4((b) => b.map((_, i) => i * 17));
  assert.match(id, /^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/);
});

test("unknown outcomes keep the key; answers retire it", () => {
  assert.equal(outcomeOf(new TypeError("Failed to fetch")), "retry");
  assert.equal(outcomeOf({ status: 503 }), "retry");
  assert.equal(outcomeOf({ status: 504 }), "retry");
  assert.equal(outcomeOf({ status: 429 }), "retry");
  assert.equal(outcomeOf({ status: 402 }), "final");
  assert.equal(outcomeOf({ status: 409 }), "final");
  assert.equal(outcomeOf(null), "final");
});
