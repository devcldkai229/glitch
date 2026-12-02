// Run: cd apps/web && node --test --experimental-strip-types src/lib/notification/live.test.ts
import assert from "node:assert/strict";
import { test } from "node:test";

import { groupByDay, relativeTime, toLive, type NotificationWire } from "./live.ts";

const base: NotificationWire = {
  id: "n1", type: "MENTION", community_id: "c1", channel_id: "ch1", actor_user_id: "u1", object_type: "message",
  object_id: "m1", object_seq: 4, thread_id: null, title: null, body_preview: "hey @kai", read: false, read_at: null,
  created_at: "2026-11-19T10:00:00Z",
};

test("headlines name the actor and the community", () => {
  const profiles = { u1: { displayName: "Linh", handle: "linh" } };
  assert.equal(toLive(base, profiles, { c1: "Dev Hub" }).headline, "Linh mentioned you in Dev Hub");
  assert.equal(toLive({ ...base, type: "REPLY" }, {}, {}).headline, "Someone replied to you");
  assert.equal(toLive({ ...base, type: "SYSTEM", actor_user_id: null, title: "member.kicked" }, {}, { c1: "Dev Hub" }).headline,
    "You were removed from Dev Hub");
  assert.equal(toLive({ ...base, type: "SYSTEM", title: "weird.code" }, {}, {}).headline, "Account update");
  const req = toLive({ ...base, type: "SYSTEM", title: "member.join_requested", channel_id: null }, profiles, { c1: "Dev Hub" });
  assert.equal(req.headline, "Linh asked to join Dev Hub");
  assert.equal(req.systemCode, "member.join_requested");
  assert.equal(toLive(base, profiles, {}).systemCode, null);
  assert.equal(toLive({ ...base, type: "SYSTEM", title: "member.join_approved" }, {}, { c1: "Dev Hub" }).headline,
    "You were accepted into Dev Hub");
  assert.equal(toLive({ ...base, type: "SYSTEM", title: "member.join_rejected" }, {}, { c1: "Dev Hub" }).headline,
    "Your request to join Dev Hub was declined");
});

test("groups by day, newest first", () => {
  const now = new Date("2026-11-19T12:00:00");
  const mk = (id: string, iso: string) => toLive({ ...base, id, created_at: iso }, {}, {});
  const groups = groupByDay([mk("a", "2026-11-19T09:00:00"), mk("b", "2026-11-18T09:00:00"), mk("c", "2026-11-15T09:00:00"), mk("d", "2026-10-01T09:00:00")], now);
  assert.deepEqual(groups.map((g) => g.label), ["Today", "Yesterday", "This week", "Earlier"]);
});

test("relative time", () => {
  const now = new Date("2026-11-19T12:00:00Z");
  assert.equal(relativeTime("2026-11-19T11:59:40Z", now), "now");
  assert.equal(relativeTime("2026-11-19T11:15:00Z", now), "45m");
  assert.equal(relativeTime("2026-11-19T07:00:00Z", now), "5h");
  assert.equal(relativeTime("2026-11-16T12:00:00Z", now), "3d");
});
