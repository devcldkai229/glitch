// Flares gifts: RATE sends per second into the rooms (cheapest gift, one
// unit each, a fresh Idempotency-Key per send). Each sender first claims its
// daily grant. 201 = committed receipt; 402/409 (out of credits) are counted
// apart and are not latency failures.
import http from "k6/http";
import { check } from "k6";
import { Counter } from "k6/metrics";
import { EDGE, params, pick, rooms, tokens } from "./lib.js";

const committed = new Counter("gift_committed");
const noFunds = new Counter("gift_no_funds");
const failed = new Counter("gift_failed");

export const options = {
  scenarios: {
    gifts: {
      executor: "constant-arrival-rate",
      rate: Number(__ENV.RATE || 30),
      timeUnit: "1s",
      duration: __ENV.DURATION || "40s",
      preAllocatedVUs: Number(__ENV.VUS || 40),
      maxVUs: Number(__ENV.MAX_VUS || 200),
    },
  },
  thresholds: {
    "http_req_duration{name:gift}": ["p(95)<500", "p(99)<1500"],
    gift_failed: ["count<5"],
  },
  summaryTrendStats: ["min", "med", "p(90)", "p(95)", "p(99)", "max"],
};

export function setup() {
  for (const t of tokens) http.post(`${EDGE}/commerce/v1/wallet/daily-grant`, null, params("api.localhost", t.token, "grant"));
  const g = http.get(`${EDGE}/commerce/v1/gifts`, params("api.localhost", tokens[0].token, "catalog")).json();
  const cheapest = g.items.slice().sort((a, b) => a.price - b.price)[0];
  return { gift: cheapest.id };
}

export default function (data) {
  const r = pick(rooms, __ITER);
  let t = pick(tokens, __ITER + __VU);
  if (t.email === r.host) t = pick(tokens, __ITER + __VU + 1); // a host cannot gift its own live
  const res = http.post(`${EDGE}/commerce/v1/broadcasts/${r.id}/gifts`, JSON.stringify({ gift_id: data.gift, quantity: 1 }),
    params("api.localhost", t.token, "gift", { headers: { "Idempotency-Key": `lt-${__VU}-${__ITER}-${Date.now()}` } }));
  if (res.status === 201) committed.add(1);
  else if (res.status === 402 || res.status === 409) noFunds.add(1);
  else failed.add(1);
  check(res, { "gift committed or no funds": (x) => [201, 402, 409].includes(x.status) });
}
