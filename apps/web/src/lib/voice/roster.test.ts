import assert from "node:assert/strict";
import { test } from "node:test";

import { applyEvent, applySnapshot, formatElapsed, isMuted, keyLabel, membersOf, userIdFromIdentity, type VoiceParticipantWire } from "./roster.ts";

const p = (user_id: string, state = "CONNECTED", extra: Partial<VoiceParticipantWire> = {}): VoiceParticipantWire => ({
  user_id, state, can_speak: true, self_mute: false, self_deaf: false, server_mute: false, server_deaf: false, ...extra,
});

test("snapshot replaces rooms and drops ended participants", () => {
  const r = applySnapshot({ a: { old: { userId: "old", connecting: false, canSpeak: true, selfMute: false, selfDeaf: false, serverMute: false, serverDeaf: false, camera: false, screen: false, fence: 1, order: 0 } } },
    ["a", "b"], [{ channel_id: "a", participants: [p("u1"), p("u2", "LEFT"), p("u3", "CONNECTING")] }]);
  assert.deepEqual(membersOf(r, "a").map((m) => m.userId), ["u1", "u3"]);
  assert.equal(membersOf(r, "a")[1].connecting, true);
  assert.deepEqual(r.b, {});
});

test("events join, update in place, move rooms and leave", () => {
  let r = applySnapshot({}, ["a", "b"], []);
  r = applyEvent(r, "a", p("u1"));
  r = applyEvent(r, "a", p("u2"));
  const order = r.a.u1.order;
  r = applyEvent(r, "a", p("u1", "CONNECTED", { self_mute: true }));
  assert.equal(r.a.u1.selfMute, true);
  assert.equal(r.a.u1.order, order, "an update keeps the arrival order");
  r = applyEvent(r, "b", p("u1"));
  assert.equal(r.a.u1, undefined, "joining b leaves a");
  assert.ok(r.b.u1);
  r = applyEvent(r, "b", p("u1", "REVOKED"));
  assert.deepEqual(r.b, {});
  const same = applyEvent(r, "b", p("ghost", "LEFT"));
  assert.equal(same, r, "leaving an unknown user is a no-op");
});

test("identity, mute and key helpers", () => {
  assert.equal(userIdFromIdentity("u:01a30000-0000-7000-8000-0000000000d1:f:3"), "01a30000-0000-7000-8000-0000000000d1");
  assert.equal(userIdFromIdentity("bot"), null);
  assert.equal(isMuted({ selfMute: false, serverMute: false, canSpeak: true }), false);
  assert.equal(isMuted({ selfMute: false, serverMute: true, canSpeak: true }), true);
  assert.equal(isMuted({ selfMute: false, serverMute: false, canSpeak: false }), true);
  assert.equal(keyLabel("KeyV"), "V");
  assert.equal(keyLabel("Digit1"), "1");
  assert.equal(keyLabel("Mouse4"), "Mouse 4");
});

test("a late event of an older connection is ignored", () => {
  let r = applySnapshot({}, ["a"], []);
  r = applyEvent(r, "a", p("u1", "CONNECTED", { fence: 2 }));
  const same = applyEvent(r, "a", p("u1", "LEFT", { fence: 1 }));
  assert.equal(same, r);
  assert.equal(applyEvent(r, "a", p("u1", "CONNECTING", { fence: 1 })), r);
  r = applyEvent(r, "a", p("u1", "LEFT", { fence: 2 }));
  assert.deepEqual(r.a, {});
});

test("camera / screen flags follow the events", () => {
  let r = applySnapshot({}, ["a"], [{ channel_id: "a", participants: [p("u1", "CONNECTED", { camera: true })] }]);
  assert.equal(r.a.u1.camera, true);
  assert.equal(r.a.u1.screen, false);
  r = applyEvent(r, "a", p("u1", "CONNECTED", { camera: false, screen: true }));
  assert.equal(r.a.u1.camera, false);
  assert.equal(r.a.u1.screen, true);
});

test("call timer format", () => {
  assert.equal(formatElapsed(3_400), "0:03");
  assert.equal(formatElapsed(754_000), "12:34");
  assert.equal(formatElapsed(3_723_000), "1:02:03");
  assert.equal(formatElapsed(-5), "0:00");
});
