// Everybody clicks the same thing: VUS clients request one URL without pause.
// Run by tools/load/bench.py burst (URL and token file come from there).
import http from "k6/http";

const token = open(__ENV.TOKEN_FILE).trim();
export const options = {
  vus: Number(__ENV.VUS || 200),
  duration: __ENV.DURATION || "6s",
  discardResponseBodies: true,
  summaryTrendStats: ["med", "p(95)", "p(99)", "max"],
};
export default function () {
  http.get(__ENV.URL, { headers: { Authorization: `Bearer ${token}` }, timeout: "30s" });
}
export function handleSummary(data) {
  const m = data.metrics;
  const d = m.http_req_duration.values;
  const f = (x) => x.toFixed(1).padStart(7);
  return {
    stdout: `${String(Math.round(m.http_reqs.values.rate)).padStart(7)} req/s  p50 ${f(d.med)}  p95 ${f(d["p(95)"])}  p99 ${f(d["p(99)"])}  max ${f(d.max)} ms  failed ${(m.http_req_failed.values.rate * 100).toFixed(2)}%  ${__ENV.NAME}\n`,
  };
}
