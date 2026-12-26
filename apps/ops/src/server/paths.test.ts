import assert from "node:assert/strict";
import { test } from "node:test";

import { opsUrl, parseSession, sameOrigin } from "./paths.ts";

test("only known services, only under /ops/v1", () => {
  assert.equal(opsUrl("payment", ["intents", "abc"], "?a=1"), "http://127.0.0.1:8096/ops/v1/intents/abc?a=1");
  assert.equal(opsUrl("identity", ["config", "platform.live.enabled"], ""), "http://127.0.0.1:8081/ops/v1/config/platform.live.enabled");
  for (const [service, path] of [
    ["evil", ["x"]],
    ["constructor", ["x"]],
    ["realtime", ["x"]],
    ["payment", []],
    ["payment", ["..", "..", "internal"]],
    ["payment", ["."]],
    ["payment", ["a/b"]],
    ["payment", ["a%2f.."]],
    ["payment", ["a?b"]],
  ] as [string, string[]][])
    assert.equal(opsUrl(service, path, ""), null, `${service}/${path}`);
});

test("writes need this origin and the custom header", () => {
  const h = (o: Record<string, string>) => new Headers({ host: "localhost:3100", origin: "http://localhost:3100", "x-ops-request": "1", ...o });
  assert.equal(sameOrigin(h({})), true);
  assert.equal(sameOrigin(h({ origin: "http://evil.test" })), false);
  assert.equal(sameOrigin(h({ origin: "null" })), false);
  assert.equal(sameOrigin(h({ "x-ops-request": "" })), false);
  assert.equal(sameOrigin(h({ "sec-fetch-site": "cross-site" })), false);
  assert.equal(sameOrigin(new Headers({ host: "localhost:3100", "x-ops-request": "1" })), false);
});

test("a session cookie is well formed and not past its end", () => {
  const handle = "a".repeat(43);
  const later = Math.floor(Date.now() / 1000) + 60;
  assert.deepEqual(parseSession(`${handle}.${later}`), { handle, expiresAt: later });
  for (const v of [undefined, "", handle, `${handle}.1000000000`, `x.${later}`, `${handle}.${later}.x`]) assert.equal(parseSession(v), null);
});
