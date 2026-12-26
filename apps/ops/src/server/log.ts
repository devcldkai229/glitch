/**
 * Structured logger of the ops BFF (logging contract, GL-ADR-061): one JSON
 * line per event on stderr, and to the Collector when
 * OTEL_EXPORTER_OTLP_ENDPOINT is set. Shipping is bounded and never waits:
 * a full queue drops lines. Pass ids, codes and counts only; never a body, a
 * cookie, a session handle or a token.
 */
export type Level = "INFO" | "WARN" | "ERROR";
export type Fields = Record<string, string | number | boolean | undefined>;

const SERVICE = "ops-bff";
const SECRET_KEY = /token|secret|password|cookie|authorization|session|ticket|email|body|payload|credential|signature/i;
const SECRET_VALUE = /eyJ[\w-]{8,}\.[\w-]{8,}\.[\w-]{8,}|bearer\s+[\w.~+/=-]{16,}|https:\/\/hooks\.slack\.com\/services\/\S+|\b(?:AKIA|ASIA)[A-Z0-9]{16}\b/gi;

/** One contract record; exported for tests. */
export function record(level: Level, msg: string, fields: Fields = {}, now = new Date()) {
  const rec: Record<string, string | number | boolean> = { time: now.toISOString(), level, msg, service: SERVICE, unit: "bff" };
  for (const [k, v] of Object.entries(fields)) {
    if (v === undefined || k in rec) continue;
    rec[k] = SECRET_KEY.test(k) ? "[REDACTED]" : typeof v === "string" ? v.replace(SECRET_VALUE, "[REDACTED]") : v;
  }
  return rec;
}

/** The path of an upstream URL with ids replaced, so lines group by route. */
export const routeOf = (url: string) =>
  new URL(url).pathname.replace(/[0-9a-f]{8}-[0-9a-f-]{27}/gi, "{id}").replace(/\/\d+(?=\/|$)/g, "/{n}");

const STANDARD = new Set(["time", "level", "msg", "service", "unit"]);
type Rec = ReturnType<typeof record>;
const SEVERITY: Record<Level, number> = { INFO: 9, WARN: 13, ERROR: 17 };
const attr = (key: string, v: string | number | boolean) => ({
  key,
  value: typeof v === "number" ? { doubleValue: v } : typeof v === "boolean" ? { boolValue: v } : { stringValue: v },
});

/** OTLP/HTTP JSON for a batch; exported for tests. */
export const otlpBody = (records: Rec[]) => ({
  resourceLogs: [
    {
      resource: { attributes: [attr("service.name", SERVICE), attr("service.instance.unit", "bff")] },
      scopeLogs: [
        {
          scope: { name: "glitch.ops.log" },
          logRecords: records.map((r) => ({
            timeUnixNano: `${Date.parse(String(r.time))}000000`,
            severityNumber: SEVERITY[r.level as Level],
            severityText: r.level,
            body: { stringValue: String(r.msg) },
            attributes: Object.entries(r).filter(([k]) => !STANDARD.has(k)).map(([k, v]) => attr(k, v)),
          })),
        },
      ],
    },
  ],
});

const QUEUE_MAX = 500;
const queue: Rec[] = [];
let timer: ReturnType<typeof setTimeout> | null = null;

function ship(rec: Rec) {
  const endpoint = process.env.OTEL_EXPORTER_OTLP_ENDPOINT;
  if (!endpoint || queue.length >= QUEUE_MAX) return;
  queue.push(rec);
  timer ??= setTimeout(() => {
    timer = null;
    const batch = queue.splice(0);
    fetch(new URL("/v1/logs", endpoint), {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(otlpBody(batch)),
      signal: AbortSignal.timeout(2_000),
    }).catch(() => {}); // Collector down: the lines are still on stderr
  }, 2_000);
  timer.unref?.();
}

function emit(level: Level, msg: string, fields?: Fields) {
  const rec = record(level, msg, fields);
  process.stderr.write(`${JSON.stringify(rec)}\n`);
  ship(rec);
}

export const log = {
  info: (msg: string, fields?: Fields) => emit("INFO", msg, fields),
  warn: (msg: string, fields?: Fields) => emit("WARN", msg, fields),
  error: (msg: string, fields?: Fields) => emit("ERROR", msg, fields),
};
