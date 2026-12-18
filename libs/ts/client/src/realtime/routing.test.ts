// Run: cd apps/web && node --test --experimental-strip-types src/lib/realtime/routing.test.ts
import assert from "node:assert/strict";
import { test } from "node:test";

import { backoffMs, closeAction, invalidationKey, retryAfterMs, routeEvent, routeResync } from "./routing.ts";

const CH = "ch-1";

test("channel messages refresh the history; thread replies refresh the thread and the root", () => {
  assert.deepEqual(routeEvent({ type: "message.created", channel_id: CH, payload: {} }), [
    { kind: "history", channelId: CH },
    { kind: "readStates" },
  ]);
  assert.deepEqual(routeEvent({ type: "message.edited", channel_id: CH, payload: {} }), [{ kind: "history", channelId: CH }]);
  assert.deepEqual(routeEvent({ type: "typing", channel_id: CH, payload: {} }), []);
  assert.deepEqual(routeEvent({ type: "message.created", channel_id: CH, payload: { thread_id: "t1" } }).map(invalidationKey),
    ["thread:t1", `history:${CH}`]);
  assert.deepEqual(routeEvent({ type: "reaction.changed", channel_id: CH, payload: {} }).map(invalidationKey), [`history:${CH}`]);
});

test("pins refresh on pin, unpin and deleting a pinned message", () => {
  assert.ok(routeEvent({ type: "message.pinned", channel_id: CH }).some((i) => i.kind === "pins"));
  assert.ok(routeEvent({ type: "message.deleted", channel_id: CH, payload: { was_pinned: true } }).some((i) => i.kind === "pins"));
  assert.ok(!routeEvent({ type: "message.deleted", channel_id: CH, payload: { was_pinned: false } }).some((i) => i.kind === "pins"));
});

test("user and community streams", () => {
  assert.deepEqual(routeEvent({ type: "notification.created", payload: { user_id: "u" } }).map(invalidationKey), ["shell", "notifications"]);
  assert.deepEqual(routeEvent({ type: "read_cursor.advanced", payload: {} }).map(invalidationKey), ["readStates", "dms"]);
  assert.deepEqual(routeEvent({ type: "member.kicked", payload: { community_id: "c1" } }).map(invalidationKey),
    ["members:c1", "workspace:c1", "shell"]);
  assert.deepEqual(routeEvent({ type: "channel.created", payload: { community_id: "c1" } }).map(invalidationKey), ["workspace:c1"]);
  assert.deepEqual(routeEvent({ type: "unknown.thing", payload: {} }), []);
});

test("resync scopes", () => {
  assert.deepEqual(routeResync({ channel_id: CH }).map(invalidationKey), [`history:${CH}`, `pins:${CH}`]);
  assert.deepEqual(routeResync({ scope: "user" }).map(invalidationKey), ["readStates", "shell", "notifications", "friends", "dms"]);
  assert.deepEqual(routeResync({ scope: "community", community_id: "c1" }).map(invalidationKey), ["workspace:c1", "members:c1"]);
});

test("backoff is jittered and capped", () => {
  assert.equal(backoffMs(0, () => 0.999), 999);
  assert.equal(backoffMs(20, () => 0.999), 29_970);
  assert.equal(backoffMs(3, () => 0), 0);
});

test("close codes", () => {
  assert.equal(closeAction(4401), "refresh-session");
  assert.equal(closeAction(4008), "reconnect");
  assert.equal(closeAction(1011), "reconnect");
  assert.equal(closeAction(1000), "stop");
  assert.equal(closeAction(4429), "reconnect");
});

test("4429 sets a reconnect floor from retry_after", () => {
  assert.equal(retryAfterMs(4429, "retry_after=3"), 3_000);
  assert.equal(retryAfterMs(4429, "garbage"), 5_000);
  assert.equal(retryAfterMs(4429, "retry_after=99999"), 5_000);
  assert.equal(retryAfterMs(1006, "retry_after=3"), 0);
});

test("GL-ADR-031: friend events and DM messages", () => {
  assert.deepEqual(routeEvent({ type: "identity.friend.requested", payload: { user_id: "u" } }).map(invalidationKey), ["friends"]);
  assert.deepEqual(
    routeEvent({ type: "message.created", channel_id: CH, payload: { direct_conversation_id: CH, channel_id: CH } }).map(invalidationKey),
    ["dms", `history:${CH}`, "readStates"],
  );
  assert.deepEqual(
    routeEvent({ type: "message.edited", channel_id: CH, payload: { channel_id: CH, community_id: null } }).map(invalidationKey),
    ["dms", `history:${CH}`],
  );
  // A community message never touches the DM inbox.
  assert.ok(!routeEvent({ type: "message.created", channel_id: CH, payload: { community_id: "c1" } }).some((i) => i.kind === "dms"));
});
