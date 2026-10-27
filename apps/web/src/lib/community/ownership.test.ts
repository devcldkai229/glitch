/**
 * Run: node --test --experimental-strip-types src/lib/community/ownership.test.ts
 */
import assert from "node:assert/strict";
import { describe, it } from "node:test";

import type { MemberRecord, OwnershipTransfer } from "../../data/community/types.ts";
import {
  acceptTransfer,
  cancelTransfer,
  canProposeTransfer,
  findPendingTransfer,
  proposeTransfer,
} from "./ownership.ts";

function member(partial: Partial<MemberRecord> & { id: string }): MemberRecord {
  return {
    communityId: "cw-signal-lab",
    displayName: "Test",
    handle: "test",
    nickname: null,
    lettermark: "T",
    joinedAt: "2025-01-01T00:00:00.000Z",
    status: "ACTIVE",
    roleIds: [],
    mutedUntil: null,
    isOwner: false,
    ...partial,
  };
}

describe("canProposeTransfer", () => {
  const ownerId = "wm-owner-sl";
  const recipient = member({ id: "wm-iris" });

  it("allows owner to propose to ACTIVE member", () => {
    const r = canProposeTransfer({
      actorIsOwner: true,
      recipient,
      ownerUserId: ownerId,
      transfers: [],
    });
    assert.equal(r.ok, true);
  });

  it("blocks self / owner recipient", () => {
    assert.equal(
      canProposeTransfer({
        actorIsOwner: true,
        recipient: member({ id: ownerId, isOwner: true }),
        ownerUserId: ownerId,
        transfers: [],
      }).ok,
      false,
    );
  });

  it("blocks banned and non-active", () => {
    assert.equal(
      canProposeTransfer({
        actorIsOwner: true,
        recipient: member({ id: "wm-x", status: "BANNED" }),
        ownerUserId: ownerId,
        transfers: [],
      }).ok,
      false,
    );
    assert.equal(
      canProposeTransfer({
        actorIsOwner: true,
        recipient: member({ id: "wm-y", status: "PENDING" }),
        ownerUserId: ownerId,
        transfers: [],
      }).ok,
      false,
    );
  });

  it("blocks when pending already exists", () => {
    const pending: OwnershipTransfer = {
      id: "xfer-1",
      communityId: "cw-signal-lab",
      fromUserId: ownerId,
      toUserId: "wm-iris",
      state: "PENDING",
      createdAt: "2026-01-01T00:00:00.000Z",
      expiresAt: "2099-01-01T00:00:00.000Z",
      version: 1,
    };
    const r = canProposeTransfer({
      actorIsOwner: true,
      recipient: member({ id: "wm-maya" }),
      ownerUserId: ownerId,
      transfers: [pending],
    });
    assert.equal(r.ok, false);
    if (!r.ok) assert.equal(r.reason, "pending_exists");
  });
});

describe("propose / accept / cancel", () => {
  it("propose → accept by recipient", () => {
    const xfer = proposeTransfer({
      communityId: "cw-signal-lab",
      fromUserId: "wm-owner-sl",
      toUserId: "wm-iris",
      version: 1,
      now: new Date("2026-01-01T00:00:00.000Z"),
    });
    assert.equal(xfer.state, "PENDING");
    assert.ok(findPendingTransfer([xfer]));

    const bad = acceptTransfer(xfer, "wm-maya");
    assert.equal(bad.ok, false);

    const ok = acceptTransfer(xfer, "wm-iris", new Date("2026-01-02T00:00:00.000Z"));
    assert.equal(ok.ok, true);
    if (ok.ok) assert.equal(ok.transfer.state, "ACCEPTED");
  });

  it("cancel by initiator only", () => {
    const xfer = proposeTransfer({
      communityId: "cw-signal-lab",
      fromUserId: "wm-owner-sl",
      toUserId: "wm-iris",
      version: 1,
    });
    assert.equal(cancelTransfer(xfer, "wm-iris").ok, false);
    const cancelled = cancelTransfer(xfer, "wm-owner-sl");
    assert.equal(cancelled.ok, true);
    if (cancelled.ok) assert.equal(cancelled.transfer.state, "CANCELLED");
  });
});
