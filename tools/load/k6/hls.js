// LL-HLS players: each VU holds a playback grant and polls like a player
// (media playlist every ~PART seconds, each new segment once). Measures the
// origin (MediaMTX + its auth callback to Broadcast Control) under N players.
import http from "k6/http";
import { check, sleep } from "k6";
import { Counter, Trend } from "k6/metrics";
import { EDGE, params, pick, rooms, split, tokens } from "./lib.js";

const playlist = new Trend("hls_playlist", true);
const segment = new Trend("hls_segment", true);
const fails = new Counter("hls_fail");

const PLAYERS = Number(__ENV.PLAYERS || 100);
const HOLD = Number(__ENV.HOLD || 60);
const POLL = Number(__ENV.POLL || 1);

export const options = {
  scenarios: {
    players: {
      executor: "ramping-vus",
      startVUs: 0,
      stages: [
        { target: PLAYERS, duration: __ENV.RAMP || "30s" },
        { target: PLAYERS, duration: `${HOLD}s` },
      ],
      gracefulRampDown: "5s",
    },
  },
  thresholds: {
    hls_playlist: ["p(95)<500", "p(99)<1500"],
    hls_segment: ["p(95)<1000", "p(99)<2500"],
    hls_fail: ["count<10"],
  },
  summaryTrendStats: ["min", "med", "p(90)", "p(95)", "p(99)", "max"],
};

const state = {};

function grantFor() {
  if (state.url) return;
  const t = pick(tokens, __VU);
  const r = pick(rooms, __VU);
  const pb = http.post(`${EDGE}/broadcast/v1/broadcasts/${r.id}/playback`, null, params("api.localhost", t.token, "playback"));
  if (pb.status !== 200) return;
  const j = pb.json();
  const { host, path } = split(j.url);
  state.host = host;
  state.base = path.slice(0, path.lastIndexOf("/") + 1);
  state.url = `${path}?grant=${encodeURIComponent(j.grant)}`;
  state.q = `grant=${encodeURIComponent(j.grant)}`;
  state.seen = {};
}

function abs(ref) {
  if (ref.startsWith("/")) return ref;
  const sep = ref.includes("?") ? "&" : "?";
  return `${state.base}${ref}${ref.includes("grant=") ? "" : sep + state.q}`;
}

export default function () {
  grantFor();
  if (!state.url) {
    fails.add(1);
    sleep(1);
    return;
  }
  // Multivariant playlist -> first variant -> its segments.
  let res = http.get(`${EDGE}${state.media || state.url}`, params(state.host, null, "playlist"));
  playlist.add(res.timings.duration);
  if (!check(res, { "playlist 200": (x) => x.status === 200 })) {
    fails.add(1);
    sleep(POLL);
    return;
  }
  const lines = String(res.body).split("\n").map((l) => l.trim()).filter((l) => l && !l.startsWith("#"));
  if (!state.media && lines.length && lines[0].includes(".m3u8")) {
    state.media = abs(lines[0]);
    return;
  }
  const last = lines[lines.length - 1];
  if (last && !state.seen[last]) {
    state.seen[last] = true;
    // The body is downloaded and dropped (responseType none): a player does
    // not need it in k6's memory; bytes come from data_received.
    const s = http.get(`${EDGE}${abs(last)}`, { ...params(state.host, null, "segment"), responseType: "none" });
    segment.add(s.timings.duration);
    if (s.status !== 200) fails.add(1);
  }
  sleep(POLL);
}
