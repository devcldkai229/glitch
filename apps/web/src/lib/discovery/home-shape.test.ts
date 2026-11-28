import assert from "node:assert/strict";
import { test } from "node:test";

import { buildHome, homeChannels, type HomeParts } from "./home-shape.ts";

const card = (id: string, channels: { id: string; name: string; channel_type: string }[] = []) => ({
  id, slug: id, name: `C ${id}`, member_count: 5, created_at: "2026-11-01T00:00:00Z", channels,
});
const fail = { ok: false as const, status: 504, code: "timeout" };

const base = (): HomeParts => ({
  interests: { ok: true, data: { topic_keys: ["tech.ai"] } },
  index: {
    ok: true,
    data: {
      items: [
        card("c1", [
          { id: "t1", name: "general", channel_type: "TEXT" },
          { id: "a1", name: "news", channel_type: "ANNOUNCEMENT" },
          { id: "v1", name: "lounge", channel_type: "VOICE" },
        ]),
      ],
    },
  },
  friends: { ok: true, data: { items: [{ user: { id: "f1", handle: "fa" } }, { user: { id: "f2", handle: "fb" } }] } },
  blocked: new Set(["f2", "bad"]),
  profiles: {},
});

test("channels are split by kind", () => {
  const h = homeChannels(base().index.ok ? (base().index as { ok: true; data: never }).data : { items: [] });
  assert.deepEqual([h.text, h.announcement, h.voice], [["t1"], ["a1"], ["v1"]]);
});

test("failed parts degrade only their sections; empty sections are omitted", () => {
  const out = buildHome({ ...base(), readStates: fail, occupancy: fail, feed: { ok: true, data: { media: [], threads: [] } } });
  assert.deepEqual(out.degraded.sort(), ["continue", "live"]);
  assert.equal(out.continue, undefined);
  assert.equal(out.live, undefined);
  assert.equal(out.highlights, undefined);
  assert.equal(out.communities?.length, 1);
});

test("blocked people never appear: friends, announcements, threads, rooms", () => {
  const out = buildHome({
    ...base(),
    announcements: { ok: true, data: { latest: [
      { id: "m1", channel_id: "a1", author_id: "bad", body: "hi", created_at: "2026-11-27T00:00:00Z" },
      { id: "m2", channel_id: "a1", author_id: "f1", body: "  launch   day ", created_at: "2026-11-27T01:00:00Z" },
    ] } },
    feed: { ok: true, data: { threads: [
      { id: "th1", channel_id: "t1", created_by: "bad", name: "x", reply_count: 2, updated_at: "2026-11-27T00:00:00Z" },
      { id: "th2", channel_id: "t1", created_by: "f1", name: "y", reply_count: 1, updated_at: "2026-11-27T00:00:00Z" },
    ] } },
    occupancy: { ok: true, data: { items: [
      { channel_id: "v1", community_id: "c1", participants: 3, cameras: 0, screens: 0, user_limit: 25, full: false, active_since: "t" },
    ] } },
    rosters: { ok: true, data: { items: [{ channel_id: "v1", participants: [{ user_id: "f1" }, { user_id: "f2" }, { user_id: "x" }] }] } },
  });
  assert.deepEqual(out.people?.map((p) => p.userId), ["f1"]);
  assert.equal(out.people?.[0].inRoom?.channelId, "v1");
  assert.deepEqual(out.announcements?.map((a) => a.messageId), ["m2"]);
  assert.equal(out.announcements?.[0].body, "launch day");
  assert.deepEqual(out.discussions?.map((d) => d.threadId), ["th2"]);
  assert.deepEqual(out.live?.[0].friendIds, ["f1"]);
  assert.equal(out.communities?.[0].liveRooms, 1);
});

test("continue lists channels read before that have unread messages", () => {
  const out = buildHome({
    ...base(),
    readStates: { ok: true, data: { items: [
      { channel_id: "t1", last_seq: 10, last_read_seq: 4, unread: 6, last_activity_at: "2026-11-27T00:00:00Z" },
      { channel_id: "a1", last_seq: 3, last_read_seq: 0, unread: 3, last_activity_at: "2026-11-27T00:00:00Z" },
    ] } },
  });
  assert.deepEqual(out.continue?.map((c) => c.channelId), ["t1"]);
  assert.equal(out.communities?.[0].unread, 9);
});

test("recommendations exclude joined communities and the spotlight", () => {
  const w = (id: string, banner?: string) => ({ id, slug: id, name: id, member_count: 1, created_at: "x", banner_v: banner });
  const out = buildHome({
    ...base(),
    spotlight: { ok: true, data: { items: [w("c1", "b"), w("s1", "b"), w("s2")] } },
    recommended: { ok: true, data: { items: [w("s1"), w("r1"), w("c1")] } },
  });
  assert.deepEqual(out.spotlight?.map((c) => c.id), ["s1", "s2"]);
  assert.deepEqual(out.recommended?.map((c) => c.id), ["r1"]);
});
