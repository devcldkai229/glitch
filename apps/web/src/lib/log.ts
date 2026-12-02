/**
 * Server-side structured logger of the BFF (logging contract, GL-ADR-061,
 * docs/observability/logging-contract.md). One JSON line per event on stderr:
 * time, level, msg, service, unit, and trace_id / span_id of the active
 * OpenTelemetry span, so a BFF log line opens the same trace as the Go
 * services it called. Secret-looking keys and JWT / bearer / Slack-hook /
 * AWS-key shaped values are replaced by [REDACTED]; never pass bodies,
 * cookies, sessions or tokens anyway.
 *
 * With OTEL_EXPORTER_OTLP_ENDPOINT set, records are also shipped to the
 * Collector (OTLP/HTTP JSON, /v1/logs) in the background: a bounded queue,
 * batches every 2 s, a 2 s timeout, and drops when full. Logging never waits
 * on the network. Server-only: never import from a client component.
 */

import { trace, type SpanContext } from "@opentelemetry/api";

export type Level = "DEBUG" | "INFO" | "WARN" | "ERROR";
export type Fields = Record<string, unknown>;

const SERVICE = "web-bff";
const UNIT = "bff";
export const REDACTED = "[REDACTED]";

const SECRET_WORDS = [
  "authorization", "password", "secret", "token", "cookie", "signature", "api_key", "apikey", "checksum",
  "cvc", "card_number", "webhook_url", "refresh", "credential", "body", "payload", "session", "email",
];
const ALLOWED = new Set(["token_use", "tokens", "token_count", "body_bytes", "session_count"]);
const SECRET_VALUES = [
  /eyJ[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}/g,
  /bearer\s+[A-Za-z0-9._~+/=-]{16,}/gi,
  /https:\/\/hooks\.slack\.com\/services\/\S+/g,
  /\b(?:AKIA|ASIA)[A-Z0-9]{16}\b/g,
];

export function keyIsSecret(key: string): boolean {
  const k = key.toLowerCase();
  if (ALLOWED.has(k)) return false;
  return SECRET_WORDS.some((w) => k === w || k.endsWith(`_${w}`) || k.startsWith(`${w}_`) || k.endsWith(w.replace("_", "")));
}

export function redact(value: unknown, depth = 0): unknown {
  if (typeof value === "string") return SECRET_VALUES.reduce((s, rx) => s.replace(rx, REDACTED), value);
  if (value instanceof Error) return { name: value.name, message: redact(value.message) };
  if (depth > 4 || value === null || typeof value !== "object") return value;
  if (Array.isArray(value)) return value.map((v) => redact(v, depth + 1));
  const out: Record<string, unknown> = {};
  for (const [k, v] of Object.entries(value)) out[k] = keyIsSecret(k) ? REDACTED : redact(v, depth + 1);
  return out;
}

/** Builds one contract record; exported for tests. */
export function record(
  level: Level,
  msg: string,
  fields: Fields = {},
  now = new Date(),
  sc: SpanContext | undefined = trace.getActiveSpan()?.spanContext(),
): Record<string, unknown> {
  const rec: Record<string, unknown> = { time: now.toISOString(), level, msg: redact(msg), service: SERVICE, unit: UNIT };
  if (sc && sc.traceId !== "00000000000000000000000000000000") {
    rec.trace_id = sc.traceId;
    rec.span_id = sc.spanId;
  }
  for (const [k, v] of Object.entries(fields)) {
    if (k in rec) continue;
    rec[k] = keyIsSecret(k) ? REDACTED : redact(v);
  }
  return rec;
}

const MIN: Record<Level, number> = { DEBUG: 10, INFO: 20, WARN: 30, ERROR: 40 };
const threshold = MIN[(process.env.LOG_LEVEL?.toUpperCase() as Level) || "INFO"] ?? MIN.INFO;

function emit(level: Level, msg: string, fields?: Fields) {
  if (MIN[level] < threshold) return;
  const rec = record(level, msg, fields);
  process.stderr.write(`${JSON.stringify(rec)}\n`);
  ship(rec);
}

export const log = {
  debug: (msg: string, fields?: Fields) => emit("DEBUG", msg, fields),
  info: (msg: string, fields?: Fields) => emit("INFO", msg, fields),
  warn: (msg: string, fields?: Fields) => emit("WARN", msg, fields),
  error: (msg: string, fields?: Fields) => emit("ERROR", msg, fields),
};

// ---- OTLP shipping (background, bounded, never blocks) --------------------

const QUEUE_MAX = 1000;
const queue: Record<string, unknown>[] = [];
let timer: ReturnType<typeof setInterval> | null = null;
let dropped = 0;

const SEVERITY: Record<string, number> = { DEBUG: 5, INFO: 9, WARN: 13, ERROR: 17 };

function attr(key: string, v: unknown) {
  if (typeof v === "number") return { key, value: Number.isInteger(v) ? { intValue: v } : { doubleValue: v } };
  if (typeof v === "boolean") return { key, value: { boolValue: v } };
  return { key, value: { stringValue: typeof v === "string" ? v : JSON.stringify(v) } };
}

/** OTLP/HTTP JSON body for a batch of contract records; exported for tests. */
export function otlpBody(records: Record<string, unknown>[]) {
  return {
    resourceLogs: [
      {
        resource: { attributes: [attr("service.name", SERVICE), attr("service.instance.unit", UNIT)] },
        scopeLogs: [
          {
            scope: { name: "glitch.web.log" },
            logRecords: records.map((r) => {
              const { time, level, msg, trace_id, span_id, ...rest } = r;
              delete rest.service; // resource attributes, not per-record
              delete rest.unit;
              return {
                timeUnixNano: String(Date.parse(String(time)) * 1_000_000),
                severityNumber: SEVERITY[String(level)] ?? 9,
                severityText: level,
                body: { stringValue: String(msg) },
                ...(trace_id ? { traceId: trace_id, spanId: span_id } : {}),
                attributes: Object.entries(rest).map(([k, v]) => attr(k, v)),
              };
            }),
          },
        ],
      },
    ],
  };
}

function ship(rec: Record<string, unknown>) {
  const endpoint = process.env.OTEL_EXPORTER_OTLP_ENDPOINT;
  if (!endpoint || process.env.NEXT_RUNTIME === "edge") return;
  if (queue.length >= QUEUE_MAX) {
    dropped++;
    return;
  }
  queue.push(rec);
  if (!timer) {
    timer = setInterval(() => void flush(endpoint), 2_000);
    (timer as { unref?: () => void }).unref?.();
  }
}

async function flush(endpoint: string) {
  if (queue.length === 0) return;
  const batch = queue.splice(0, 200);
  if (dropped > 0) {
    batch.push(record("WARN", "log: records dropped (queue full)", { count: dropped }));
    dropped = 0;
  }
  try {
    // node:http, not fetch: the instrumented fetch would trace every export.
    const { request } = await import("node:http");
    const url = new URL("/v1/logs", endpoint);
    const payload = JSON.stringify(otlpBody(batch));
    await new Promise<void>((resolve) => {
      const req = request(
        url,
        { method: "POST", headers: { "Content-Type": "application/json", "Content-Length": Buffer.byteLength(payload) }, timeout: 2_000 },
        (res) => {
          res.resume();
          res.on("end", resolve);
        },
      );
      req.on("timeout", () => req.destroy());
      req.on("error", () => resolve()); // Collector down: the lines are still on stderr
      req.end(payload);
    });
  } catch {
    /* never let telemetry fail a request */
  }
}
