/**
 * Run: node --test --experimental-strip-types src/lib/community/invites-admin.test.ts
 */
import assert from "node:assert/strict";
import { describe, it } from "node:test";

import {
  canShowRawCode,
  createManagedInvite,
  generateRawInviteCode,
  refreshInviteStatus,
  revokeInvite,
} from "./invites-admin.ts";

describe("invites-admin", () => {
  it("creates invite with ephemeral raw code and prefix", () => {
    const { invite, rawCode } = createManagedInvite({
      communityId: "cw-signal-lab",
      creatorId: "wm-owner-sl",
      maxUses: 5,
      expiresAt: "2099-01-01T00:00:00.000Z",
      requireApproval: false,
      now: new Date("2026-01-01T00:00:00.000Z"),
    });
    assert.equal(invite.status, "ACTIVE");
    assert.equal(invite.usesRemaining, 5);
    assert.ok(rawCode.startsWith("demo-"));
    assert.ok(rawCode.includes(invite.codePrefix));
    assert.notEqual(invite.codePrefix, rawCode);
  });

  it("raw codes look fictional", () => {
    const code = generateRawInviteCode("abcd");
    assert.match(code, /^demo-abcd-/);
  });

  it("revoke and expiry/exhausted", () => {
    const { invite } = createManagedInvite({
      communityId: "cw-x",
      creatorId: "u1",
      maxUses: 1,
      expiresAt: "2020-01-01T00:00:00.000Z",
      requireApproval: false,
    });
    const revoked = revokeInvite(invite);
    assert.equal(revoked.status, "REVOKED");

    const expired = refreshInviteStatus(invite, new Date("2026-01-01"));
    assert.equal(expired.status, "EXPIRED");

    const exhausted = refreshInviteStatus(
      { ...invite, expiresAt: null, usesRemaining: 0 },
      new Date("2026-01-01"),
    );
    assert.equal(exhausted.status, "EXHAUSTED");
  });

  it("one-time reveal map", () => {
    assert.equal(canShowRawCode("inv-1", {}), false);
    assert.equal(canShowRawCode("inv-1", { "inv-1": "demo-x" }), true);
  });
});
