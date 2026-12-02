// Run: cd apps/web && node --test --experimental-strip-types src/lib/log.test.ts
import assert from "node:assert/strict";
import { test } from "node:test";

import type { SpanContext } from "@opentelemetry/api";

import { REDACTED, keyIsSecret, otlpBody, record, redact } from "./log.ts";

// Credential-shaped values are built at runtime (secrets handling).
const jwt = () => "eyJ" + "a".repeat(12) + "." + "eyJ" + "b".repeat(12) + "." + "c".repeat(16);
const hook = () => "https://hooks." + "slack.com/services/T0/B0/" + "z".repeat(8);

test("record follows the logging contract", () => {
  const r = record("WARN", "bff: upstream 5xx", { upstream: "payment", status: 503 }, new Date("2026-12-02T10:00:00Z"));
  assert.deepEqual(
    { time: r.time, level: r.level, msg: r.msg, service: r.service, unit: r.unit, upstream: r.upstream, status: r.status },
    { time: "2026-12-02T10:00:00.000Z", level: "WARN", msg: "bff: upstream 5xx", service: "web-bff", unit: "bff", upstream: "payment", status: 503 },
  );
  assert.equal("trace_id" in r, false);
});

test("record carries the active span's trace id", () => {
  const sc: SpanContext = { traceId: "4bf92f3577b34da6a3ce929d0e0e4736", spanId: "00f067aa0ba902b7", traceFlags: 1 };
  const r = record("INFO", "x", {}, new Date(), sc);
  assert.equal(r.trace_id, sc.traceId);
  assert.equal(r.span_id, sc.spanId);
  const invalid = record("INFO", "x", {}, new Date(), { ...sc, traceId: "0".repeat(32) });
  assert.equal("trace_id" in invalid, false);
});

test("secrets never reach a record", () => {
  const r = record("ERROR", "upstream said " + jwt(), {
    access_token: "t-1",
    refreshToken: "r-1",
    cookie: "sid=1",
    email: "a@b.c",
    note: "see " + hook(),
    err: new Error("Bearer " + "x".repeat(24)),
    token_count: 3,
    nested: { session: "s-1", id: "ok-1" },
  });
  const text = JSON.stringify(r);
  for (const leak of [jwt(), "t-1", "r-1", "sid=1", "a@b.c", hook(), "x".repeat(24), "s-1"]) {
    assert.equal(text.includes(leak), false, `leaked ${leak}`);
  }
  assert.equal(r.token_count, 3);
  assert.equal((r.nested as Record<string, unknown>).id, "ok-1");
  assert.equal(keyIsSecret("token_use"), false);
  assert.equal(redact("plain"), "plain");
  assert.equal(r.access_token, REDACTED);
});

test("OTLP body maps level, trace ids and attributes", () => {
  const body = otlpBody([
    { time: "2026-12-02T10:00:00.000Z", level: "WARN", msg: "m", service: "web-bff", unit: "bff", trace_id: "4bf92f3577b34da6a3ce929d0e0e4736", span_id: "00f067aa0ba902b7", status: 503 },
  ]);
  const rl = body.resourceLogs[0];
  assert.deepEqual(rl.resource.attributes[0], { key: "service.name", value: { stringValue: "web-bff" } });
  const lr = rl.scopeLogs[0].logRecords[0] as Record<string, unknown>;
  assert.equal(lr.severityNumber, 13);
  assert.equal(lr.traceId, "4bf92f3577b34da6a3ce929d0e0e4736");
  assert.equal(lr.timeUnixNano, String(Date.parse("2026-12-02T10:00:00.000Z") * 1_000_000));
  assert.deepEqual(lr.attributes, [{ key: "status", value: { intValue: 503 } }]);
});
