// Live chat over the Realtime live lane: VIEWERS sockets spread over the
// rooms stay connected for HOLD; SENDERS of them chat every SEND_EVERY seconds.
// chat_delivery = time from send to arrival at every other viewer in the room.
import http from "k6/http";
import { check, sleep } from "k6";
import { Counter, Trend } from "k6/metrics";
import { WebSocket } from "k6/websockets";
import { EDGE, params, pick, rooms, split, tokens } from "./lib.js";

const delivery = new Trend("chat_delivery", true);
const connectTime = new Trend("ws_connect", true);
const received = new Counter("chat_received");
const sent = new Counter("chat_sent");
const wsErrors = new Counter("ws_errors");
const batches = new Counter("ws_batches");

const VIEWERS = Number(__ENV.VIEWERS || 200);
const HOLD = Number(__ENV.HOLD || 60);
const SENDERS = Number(__ENV.SENDERS || 10);
const SEND_EVERY = Number(__ENV.SEND_EVERY || 2);

export const options = {
  scenarios: {
    viewers: {
      executor: "ramping-vus",
      startVUs: 0,
      stages: [
        { target: VIEWERS, duration: __ENV.RAMP || "30s" },
        { target: VIEWERS, duration: `${HOLD}s` },
      ],
      gracefulRampDown: "5s",
      gracefulStop: "10s",
    },
  },
  thresholds: {
    chat_delivery: ["p(95)<500", "p(99)<1500"],
    ws_connect: ["p(95)<1000"],
  },
  summaryTrendStats: ["min", "med", "p(90)", "p(95)", "p(99)", "max"],
};

export default function () {
  const t = pick(tokens, __VU);
  const r = pick(rooms, __VU);
  const tk = http.post(`${EDGE}/broadcast/v1/broadcasts/${r.id}/ticket`, null, params("api.localhost", t.token, "ticket"));
  if (!check(tk, { "ticket 200": (x) => x.status === 200 })) {
    wsErrors.add(1);
    sleep(1);
    return;
  }
  const { ticket, ws_url: wsURL } = tk.json();
  // The lane URL is used as given (local: ws://127.0.0.1:8095/live/ws); a
  // *.localhost host goes through the edge with its Host header.
  const { host, path } = split(wsURL);
  const direct = !host.endsWith(".localhost");
  const url = direct ? `${wsURL}?ticket=${encodeURIComponent(ticket)}` : `${EDGE.replace("http", "ws")}${path}?ticket=${encodeURIComponent(ticket)}`;
  const started = Date.now();
  const ws = new WebSocket(url, null, direct ? {} : { headers: { Host: host } });
  const sender = __VU <= SENDERS;
  let timer = null;
  ws.onopen = () => {
    connectTime.add(Date.now() - started);
    if (sender) {
      timer = setInterval(() => {
        ws.send(JSON.stringify({ type: "chat", text: `lt:${Date.now()}`, nonce: `${__VU}-${Date.now()}` }));
        sent.add(1);
      }, SEND_EVERY * 1000);
    }
    setTimeout(() => {
      if (timer) clearInterval(timer);
      ws.close();
    }, HOLD * 1000);
  };
  const onFrame = (f) => {
    if (f.type === "chat" && typeof f.text === "string" && f.text.startsWith("lt:")) {
      delivery.add(Date.now() - Number(f.text.slice(3)));
      received.add(1);
    }
  };
  ws.onmessage = (e) => {
    const f = JSON.parse(e.data);
    if (f.type === "batch") {
      batches.add(1);
      f.frames.forEach(onFrame);
    } else onFrame(f);
  };
  ws.onerror = () => {
    wsErrors.add(1);
    sleep(1); // never spin: a failed socket waits before the VU retries
  };
}
