// Run: cd apps/web && node --test --experimental-strip-types src/lib/bff/shell-shape.test.ts
import assert from "node:assert/strict";
import { test } from "node:test";

import { buildShell } from "./shell-shape.ts";
import { BFF_SESSION, sessionCredential, stripBrowserSession } from "./session-shape.ts";

const ok = <T,>(data: T) => ({ ok: true as const, data });
const fail = (code: string) => ({ ok: false as const, status: 503, code });

const me = { id: "u1", handle: "kai", display_name: "Kai", status: "ACTIVE", avatar_kind: "DICEBEAR", onboarding_completed_at: "2026-01-01" };
const communities = { items: [{ id: "c1", slug: "dev", name: "Dev", member_count: 12 }, { id: "c2", slug: "art", name: "Art", member_count: 3 }] };
const badges = { communities: [{ community_id: "c1", count: 4, channels: [{ channel_id: "ch1", count: 3 }, { channel_id: "ch2", count: 1 }] }] };

test("joins communities with mention badges", () => {
  const s = buildShell({
    me: ok(me), communities: ok(communities), unread: ok({ count: 7, capped: false }), badges: ok(badges),
    billing: ok({ plan: { code: "PLUS", name: "Plus", tier_rank: 10 }, subscription: { status: "ACTIVE" } }),
  });
  assert.deepEqual(s.errors, {});
  assert.equal(s.me?.displayName, "Kai");
  assert.equal(s.me?.onboardingCompleted, true);
  assert.equal(s.communities?.[0].mentions, 4);
  assert.deepEqual(s.communities?.[0].channelMentions, { ch1: 3, ch2: 1 });
  assert.equal(s.communities?.[1].mentions, 0);
  assert.deepEqual(s.notifications, { unread: 7, capped: false });
  assert.deepEqual(s.plan, { code: "PLUS", name: "Plus", status: "ACTIVE", tierRank: 10 });
});

test("a failed part degrades to null with an error entry, the rest still renders", () => {
  const s = buildShell({
    me: ok(me), communities: ok(communities), unread: fail("unavailable"), badges: fail("timeout"),
    billing: ok({ plan: null, subscription: null }),
  });
  assert.equal(s.notifications, null);
  assert.equal(s.communities?.length, 2);
  assert.equal(s.communities?.[0].mentions, 0);
  assert.deepEqual(s.errors, { notifications: "unavailable", badges: "timeout" });
  assert.equal(s.plan?.code, "FREE");
});

test("the browser session never carries tokens", () => {
  const out = JSON.parse(stripBrowserSession(JSON.stringify({ user: { name: "k" }, accessToken: "eyJ...", idToken: "x", handle: "kai" })));
  assert.equal(out.accessToken, undefined);
  assert.equal(out.idToken, undefined);
  assert.equal(out.handle, "kai");
  assert.equal(stripBrowserSession("{}"), "{}");
  assert.equal(stripBrowserSession("not json"), "not json");
  assert.equal(sessionCredential(null), undefined);
  assert.equal(sessionCredential({ user: {} }), BFF_SESSION);
});
