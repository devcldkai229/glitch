// Run: cd apps/web && node --test --experimental-strip-types src/lib/rtc/quality.test.ts
import assert from "node:assert/strict";
import { test } from "node:test";

import { summarize, type Counters } from "./quality.ts";

test("first read only primes the counters; the next one gives interval loss", () => {
  const prev: Counters = new Map();
  const first = summarize(
    [{ id: "in-a", type: "inbound-rtp", kind: "audio", packetsLost: 10, packetsReceived: 1000, jitter: 0.012 }],
    prev,
  );
  // Jitter is a gauge, so it is reported at once; loss needs two reads.
  assert.deepEqual(first, [{ kind: "audio", direction: "inbound", freezes: 0, jitter_ms: 12 }]);
  const second = summarize(
    [
      { id: "in-a", type: "inbound-rtp", kind: "audio", packetsLost: 30, packetsReceived: 1980, jitter: 0.02 },
      { id: "pair", type: "candidate-pair", nominated: true, state: "succeeded", currentRoundTripTime: 0.085 },
    ],
    prev,
  );
  assert.deepEqual(second, [{ kind: "audio", direction: "inbound", freezes: 0, loss: 0.02, jitter_ms: 20, rtt_ms: 85 }]);
});

test("video freezes and outbound loss from remote-inbound-rtp", () => {
  const prev: Counters = new Map([["in-v", { lost: 0, received: 500, freezes: 1 }]]);
  const out = summarize(
    [
      { id: "in-v", type: "inbound-rtp", kind: "video", packetsLost: 0, packetsReceived: 800, freezeCount: 4 },
      { id: "ri-a", type: "remote-inbound-rtp", kind: "audio", fractionLost: 0.05, roundTripTime: 0.12 },
      { id: "ri-a2", type: "remote-inbound-rtp", kind: "audio", fractionLost: 0.15, roundTripTime: 0.08 },
    ],
    prev,
  );
  assert.deepEqual(out, [
    { kind: "video", direction: "inbound", freezes: 3, loss: 0 },
    { kind: "audio", direction: "outbound", freezes: 0, loss: 0.1, rtt_ms: 100 },
  ]);
});

test("counter resets (a new stream with the same id) never go negative", () => {
  const prev: Counters = new Map([["in-a", { lost: 50, received: 5000, freezes: 0 }]]);
  const out = summarize([{ id: "in-a", type: "inbound-rtp", kind: "audio", packetsLost: 0, packetsReceived: 10 }], prev);
  assert.deepEqual(out, []);
  assert.deepEqual(prev.get("in-a"), { lost: 0, received: 10, freezes: 0 });
});
