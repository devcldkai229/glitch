/**
 * Run: node --test --experimental-strip-types src/lib/community/membership.test.ts
 */
import assert from "node:assert/strict";
import { describe, it } from "node:test";

import { COMMUNITY_WORLDS, inviteByCode } from "../../data/community/fixtures.ts";
import {
  attemptInviteRedeem,
  attemptJoin,
  joinCtaFor,
} from "./membership.ts";

function world(id: string) {
  const w = COMMUNITY_WORLDS.find((c) => c.id === id);
  assert.ok(w);
  return w;
}

describe("attemptJoin", () => {
  it("opens OPEN communities", () => {
    const out = attemptJoin(world("cw-pixel-forge"), "NONE");
    assert.equal(out.ok, true);
    if (out.ok) assert.equal(out.next, "ACTIVE");
  });

  it("pends APPROVAL communities", () => {
    const out = attemptJoin(world("cw-orbit-ai"), "NONE");
    assert.equal(out.ok, true);
    if (out.ok) assert.equal(out.next, "PENDING");
  });

  it("blocks INVITE_ONLY without invite", () => {
    const out = attemptJoin(world("cw-invite-garden"), "NONE");
    assert.equal(out.ok, false);
  });

  it("blocks banned and full", () => {
    assert.equal(attemptJoin(world("cw-banned-outpost"), "BANNED").ok, false);
    assert.equal(attemptJoin(world("cw-full-house"), "NONE").ok, false);
  });
});

describe("invite redeem", () => {
  it("redeems valid open invite", () => {
    const invite = inviteByCode("demo-open");
    assert.ok(invite);
    const out = attemptInviteRedeem(invite, world(invite.communityId), "NONE");
    assert.equal(out.ok, true);
    if (out.ok) assert.equal(out.next, "ACTIVE");
  });

  it("rejects expired / exhausted / revoked", () => {
    for (const code of ["demo-expired", "demo-exhausted", "demo-revoked"]) {
      const invite = inviteByCode(code);
      assert.ok(invite);
      const out = attemptInviteRedeem(invite, world(invite.communityId), "NONE");
      assert.equal(out.ok, false, code);
    }
  });
});

describe("joinCtaFor", () => {
  it("labels ACTIVE as open", () => {
    assert.equal(joinCtaFor(world("cw-signal-lab"), "ACTIVE").kind, "open");
  });
});
