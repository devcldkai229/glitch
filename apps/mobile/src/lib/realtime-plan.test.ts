import { test } from "node:test";
import assert from "node:assert/strict";
import { coalesce, planFrame } from "./realtime-plan.ts";

const ev = (type: string, payload: Record<string, unknown>, extra: Record<string, unknown> = {}) => ({
  op: "ev",
  d: { type, channel_id: "c1", payload, ...extra },
});

test("new message: catch up after the last seq, clear typing, move unread", () => {
  const w = planFrame(ev("message.created", { author_id: "u1", community_id: "k" }, { seq: 9 }));
  assert.deepEqual(w, [
    { kind: "catchUp", channelId: "c1" },
    { kind: "typingDone", channelId: "c1", userId: "u1" },
    { kind: "invalidate", key: "readStates" },
  ]);
});

test("edit with a seq: a window, not a full refetch", () => {
  assert.deepEqual(planFrame(ev("message.updated", { community_id: "k" }, { seq: 4 })), [
    { kind: "window", channelId: "c1", seq: 4 },
  ]);
});

test("typing is ephemeral", () => {
  assert.deepEqual(planFrame(ev("typing", { user_id: "u2" })), [{ kind: "typing", channelId: "c1", userId: "u2" }]);
});

test("notification events refresh the shell and the list", () => {
  assert.deepEqual(planFrame({ op: "ev", d: { type: "notification.created", payload: {} } }), [
    { kind: "invalidate", key: "shell" },
    { kind: "invalidate", key: "notifications" },
  ]);
});

test("a burst of 20 messages costs one catch-up", () => {
  const work = Array.from({ length: 20 }, (_, i) => planFrame(ev("message.created", { author_id: "u1" }, { seq: i }))).flat();
  const out = coalesce(work);
  assert.equal(out.filter((w) => w.kind === "catchUp").length, 1);
  assert.equal(out.filter((w) => w.kind === "invalidate" && w.key === "readStates").length, 1);
});

test("revoked drops subscriptions and refreshes the shell", () => {
  const w = planFrame({ op: "revoked", d: { channel_ids: ["c1"] } });
  assert.equal(w[0]?.kind, "revoked");
});

test("a thread reply refreshes the thread and the root's counter", () => {
  const w = planFrame(ev("message.created", { thread_id: "t1", community_id: "k" }, { seq: 3 }));
  assert.ok(w.some((x) => x.kind === "invalidate" && x.key === "thread:t1"));
  assert.ok(w.some((x) => x.kind === "invalidate" && x.key === "history:c1"));
  assert.ok(!w.some((x) => x.kind === "catchUp"));
});

test("pin changes refresh the pins list", () => {
  const w = planFrame(ev("message.pinned", { community_id: "k" }, { seq: 5 }));
  assert.ok(w.some((x) => x.kind === "invalidate" && x.key === "pins:c1"));
});

test("cosmetic triggers go to the effect host, not the cache", () => {
  const p = { trigger_id: "t1", kind: "entrance", user_id: "u1", community_id: "k", render: { asset: "a" } };
  assert.deepEqual(planFrame({ op: "ev", d: { type: "cosmetic.trigger", payload: p } }), [{ kind: "fx", trigger: p }]);
  assert.deepEqual(planFrame({ op: "ev", d: { type: "cosmetic.trigger", payload: {} } }), []);
});
