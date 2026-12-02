// Run: cd apps/web && node --test --experimental-strip-types src/lib/bff/rate-limit.test.ts
import assert from "node:assert/strict";
import { test } from "node:test";

import { clientIp, takeToken } from "./rate-limit.ts";

test("token bucket: burst then refill", () => {
  const b = { capacity: 3, refillPerSec: 1 };
  let state: { tokens: number; ts: number } | null = null;
  const t0 = 1_000_000;
  for (let i = 0; i < 3; i++) {
    const [ok, , left] = takeToken(state, b, t0);
    assert.equal(ok, true);
    state = { tokens: left, ts: t0 };
  }
  const [ok, retry] = takeToken(state, b, t0);
  assert.equal(ok, false);
  assert.equal(retry, 1000);
  const [later] = takeToken(state, b, t0 + 1000);
  assert.equal(later, true);
});

test("client ip", () => {
  // A spoofed left hop is ignored: Traefik appended the real peer last.
  assert.equal(clientIp(new Headers({ "x-forwarded-for": "1.2.3.4, 203.0.113.9" })), "203.0.113.9");
  assert.equal(clientIp(new Headers({ "x-forwarded-for": "1.2.3.4, 203.0.113.9, 10.0.0.1" }), 2), "203.0.113.9");
  assert.equal(clientIp(new Headers({ "x-forwarded-for": "203.0.113.9" }), 3), "203.0.113.9");
  assert.equal(clientIp(new Headers({})), "direct");
});
