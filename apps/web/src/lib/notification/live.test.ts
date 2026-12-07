// Run: cd apps/web && node --test --experimental-strip-types src/lib/notification/live.test.ts
import assert from "node:assert/strict";
import { test } from "node:test";

import { dailyDigestPreview, groupByDay, relativeTime, toLive, type NotificationWire } from "./live.ts";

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

test("payment rows say what happened to the money and open its page", () => {
  const pay = (title: string, preview: object) =>
    toLive({ ...base, type: "PAYMENT", community_id: null, channel_id: null, actor_user_id: null, object_type: "payment",
      title, body_preview: JSON.stringify(preview) }, {}, {});
  const paid = pay("payment.succeeded", { purpose: "TOPUP", amount_minor: 50000, currency: "VND" });
  assert.match(paid.headline, /^Your Coin top-up of .*50,000.* went through$/);
  assert.equal(paid.preview, null);
  assert.equal(paid.paymentPurpose, "TOPUP");
  const refund = pay("payment.refunded", { purpose: "SUBSCRIPTION", amount_minor: 99000, currency: "VND", refund_reason: "DUPLICATE_PAYMENT" });
  assert.match(refund.headline, /was refunded to you$/);
  assert.equal(refund.preview, "This invoice had already been paid.");
  assert.equal(refund.paymentPurpose, "SUBSCRIPTION");
  assert.match(pay("payment.refund_failed", { amount_minor: 1000 }).headline, /is delayed$/);
  assert.equal(pay("payment.failed", { amount_minor: 1000 }).preview, "No money was taken. You can try again.");
  // A broken preview still renders.
  const broken = toLive({ ...base, type: "PAYMENT", title: "payment.succeeded", body_preview: "{" }, {}, {});
  assert.match(broken.headline, /^Payment of .* received$/);
});

test("meeting notes rows (AI-11) use localized copy, never the payload, and keep the session id", () => {
  const ready = toLive({ ...base, type: "MEETING_NOTES", actor_user_id: null, object_type: "meeting", object_id: "s1",
    title: "voice_memory.report.ready", body_preview: '{"status":"READY"}' }, {}, { c1: "Dev Hub" });
  assert.equal(ready.headline, "Your meeting notes are ready");
  assert.equal(ready.preview, null);
  assert.equal(ready.objectId, "s1");
  const action = toLive({ ...base, type: "MEETING_NOTES", object_type: "meeting", object_id: "s1",
    title: "voice_memory.action_item.confirmed", body_preview: '{"item_id":"i1"}' }, {}, {});
  assert.equal(action.headline, "An action item from a meeting was assigned to you");
  assert.equal(action.preview, null);
});

test("daily digest rows (AI-5) use localized copy, keep the date, and never show the payload", () => {
  const row = toLive({ ...base, type: "SYSTEM", actor_user_id: null, community_id: null, object_type: "daily_digest",
    object_id: "d1", title: "catchup.digest_ready", body_preview: '{"local_date":"2026-12-07","communities":2}' }, {}, {});
  assert.equal(row.headline, "Your daily digest is ready: 2 communities");
  assert.equal(row.preview, null);
  assert.equal(row.digestDate, "2026-12-07");
  assert.equal(row.systemCode, "catchup.digest_ready");
  const broken = toLive({ ...base, type: "SYSTEM", title: "catchup.digest_ready", body_preview: '{"local_date":"../x"}' }, {}, {});
  assert.equal(broken.digestDate, null);
  assert.equal(dailyDigestPreview(null).communities, 0);
});
