// Run: cd apps/web && node --test --experimental-strip-types src/lib/bff/identity-auth.test.ts
import assert from "node:assert/strict";
import { test } from "node:test";

import { identityAuthHeaders, rejectCrossSiteAuthPost } from "./identity-auth.ts";

test("cross-site or non-JSON auth posts are refused", () => {
  process.env.NEXTAUTH_URL = "http://localhost:3000";
  const ok = new Headers({ origin: "http://localhost:3000", "content-type": "application/json" });
  assert.equal(rejectCrossSiteAuthPost("POST", ok), null);
  const evil = new Headers({ origin: "https://evil.example", "content-type": "application/json" });
  assert.notEqual(rejectCrossSiteAuthPost("POST", evil), null);
  const form = new Headers({ origin: "http://localhost:3000", "content-type": "text/plain" });
  assert.notEqual(rejectCrossSiteAuthPost("POST", form), null);
  const noType = new Headers({ "sec-fetch-site": "same-origin" });
  assert.notEqual(rejectCrossSiteAuthPost("POST", noType), null);
});

test("client IP is forwarded only with the internal key", () => {
  const incoming = new Headers({ "x-forwarded-for": "203.0.113.9" });
  delete process.env.IDENTITY_INTERNAL_KEY;
  assert.equal(identityAuthHeaders(incoming)["X-Glitch-Client-IP"], undefined);
  process.env.IDENTITY_INTERNAL_KEY = "test-key";
  const h = identityAuthHeaders(incoming);
  assert.equal(h["X-Glitch-Client-IP"], "203.0.113.9");
  assert.equal(h["X-Glitch-Internal-Key"], "test-key");
  assert.equal(identityAuthHeaders(new Headers())["X-Glitch-Client-IP"], undefined);
});
