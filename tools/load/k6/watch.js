// Watch admission: a viewer opens a live (playback grant + live-lane ticket).
// Open model: RATE new viewers per second for DURATION, spread over the rooms.
import http from "k6/http";
import { check } from "k6";
import { EDGE, params, pick, rooms, tokens } from "./lib.js";

export const options = {
  scenarios: {
    admission: {
      executor: "ramping-arrival-rate",
      startRate: 5,
      timeUnit: "1s",
      preAllocatedVUs: Number(__ENV.VUS || 50),
      maxVUs: Number(__ENV.MAX_VUS || 300),
      stages: [
        { target: Number(__ENV.RATE || 100), duration: __ENV.RAMP || "20s" },
        { target: Number(__ENV.RATE || 100), duration: __ENV.DURATION || "40s" },
      ],
    },
  },
  thresholds: {
    "http_req_duration{name:playback}": ["p(95)<250", "p(99)<600"],
    "http_req_duration{name:ticket}": ["p(95)<250", "p(99)<600"],
    "checks": ["rate>0.995"],
  },
  summaryTrendStats: ["min", "med", "p(90)", "p(95)", "p(99)", "max"],
};

export default function () {
  const t = pick(tokens, __ITER + __VU);
  const r = pick(rooms, __ITER);
  const pb = http.post(`${EDGE}/broadcast/v1/broadcasts/${r.id}/playback`, null, params("api.localhost", t.token, "playback"));
  check(pb, { "playback 200": (x) => x.status === 200 });
  const tk = http.post(`${EDGE}/broadcast/v1/broadcasts/${r.id}/ticket`, null, params("api.localhost", t.token, "ticket"));
  check(tk, { "ticket 200": (x) => x.status === 200 });
}
