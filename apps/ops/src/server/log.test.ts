import assert from "node:assert/strict";
import { test } from "node:test";

import { otlpBody, record, routeOf } from "./log.ts";

test("a record follows the logging contract", () => {
  const r = record("WARN", "ops: upstream failed", { status: 503, code: undefined }, new Date("2026-12-26T00:00:00Z"));
  assert.deepEqual(r, { time: "2026-12-26T00:00:00.000Z", level: "WARN", msg: "ops: upstream failed", service: "ops-bff", unit: "bff", status: 503 });
});

test("secret keys and secret-looking values never leave the process", () => {
  const jwt = ["eyJhbGciOiJSUzI1", "eyJzdWIiOiJ4eHh4", "c2lnbmF0dXJl"].join(".");
  const r = record("ERROR", "x", { access_token: "abc", session_handle: "h", error: `refused ${jwt}` });
  assert.equal(r.access_token, "[REDACTED]");
  assert.equal(r.session_handle, "[REDACTED]");
  assert.equal(r.error, "refused [REDACTED]");
});

test("routes carry no ids", () => {
  assert.equal(routeOf("http://h:1/ops/v1/users/0190a1b2-0000-7000-8000-000000000001/orders/42?q=a@b.c"), "/ops/v1/users/{id}/orders/{n}");
});

test("OTLP body keeps severity and moves the service to the resource", () => {
  const b = otlpBody([record("ERROR", "x", { status: 500 }, new Date(1000))]).resourceLogs[0];
  assert.equal(b.resource.attributes[0].value.stringValue, "ops-bff");
  const l = b.scopeLogs[0].logRecords[0];
  assert.equal(l.severityNumber, 17);
  assert.equal(l.timeUnixNano, "1000000000");
  assert.deepEqual(l.attributes, [{ key: "status", value: { doubleValue: 500 } }]);
});
