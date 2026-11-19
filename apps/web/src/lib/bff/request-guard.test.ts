// Run: cd apps/web && node --test --experimental-strip-types src/lib/bff/request-guard.test.ts
import assert from "node:assert/strict";
import { test } from "node:test";

import { appOriginFrom, BodyTooLarge, checkSameOrigin, readBoundedBody } from "./request-guard.ts";

const APP = "http://localhost:3000";
const h = (o: Record<string, string>) => new Headers(o);

test("writes must come from our origin", () => {
  assert.equal(checkSameOrigin("GET", h({ origin: "https://evil.example" }), APP), null);
  assert.equal(checkSameOrigin("POST", h({ origin: APP }), APP), null);
  assert.notEqual(checkSameOrigin("POST", h({ origin: "https://evil.example" }), APP), null);
  assert.notEqual(checkSameOrigin("DELETE", h({ origin: "http://other.localhost:3000" }), APP), null);
  assert.notEqual(checkSameOrigin("POST", h({ "sec-fetch-site": "cross-site" }), APP), null);
  assert.notEqual(checkSameOrigin("PUT", h({ "sec-fetch-site": "same-site" }), APP), null);
  assert.equal(checkSameOrigin("POST", h({ "sec-fetch-site": "same-origin" }), APP), null);
  assert.equal(checkSameOrigin("POST", h({}), APP), null);
  assert.equal(appOriginFrom("http://localhost:3000/"), APP);
  assert.equal(appOriginFrom("not a url"), null);
});

test("body is bounded by bytes", async () => {
  const req = (body: string, len?: string) =>
    new Request("http://x/", { method: "POST", body, headers: len ? { "content-length": len } : {} });
  assert.equal(await readBoundedBody(req('{"a":1}'), 100), '{"a":1}');
  await assert.rejects(readBoundedBody(req("x".repeat(10), "999999"), 100), BodyTooLarge);
  // 60 two-byte characters = 120 bytes > 100 even though length is 60.
  await assert.rejects(readBoundedBody(req("é".repeat(60)), 100), BodyTooLarge);
  assert.equal(await readBoundedBody(req(""), 100), undefined);
});
