/**
 * Run: node --test --experimental-strip-types src/lib/community/moderation.test.ts
 */
import assert from "node:assert/strict";
import { describe, it } from "node:test";

import type { BanRecord, MemberRecord } from "../../data/community/types.ts";
import {
  applyBan,
  applyKick,
  applyTimeout,
  applyUnban,
  canModerateTarget,
} from "./moderation.ts";
import { canEditRole, canGrantBit } from "./permissions.ts";
import { effectiveChannelPermissions } from "./effective-permissions.ts";
import type { ChannelNode, CommunityRole } from "../../data/community/types.ts";

const owner: MemberRecord = {
  id: "o",
  communityId: "c",
  displayName: "Owner",
  handle: "o",
  nickname: null,
  lettermark: "O",
  joinedAt: "2025-01-01T00:00:00.000Z",
  status: "ACTIVE",
  roleIds: [],
  mutedUntil: null,
  isOwner: true,
};

const member: MemberRecord = {
  ...owner,
  id: "m",
  displayName: "Mem",
  handle: "m",
  isOwner: false,
  roleIds: ["everyone"],
};

describe("hierarchy / grant", () => {
  it("cannot edit higher or default role", () => {
    const def: CommunityRole = {
      id: "everyone",
      communityId: "c",
      name: "@everyone",
      color: "#fff",
      priority: 0,
      isDefault: true,
      isManaged: true,
      allowBits: [],
      denyBits: [],
      memberCountApprox: 1,
      version: 1,
    };
    assert.equal(canEditRole(50, def).ok, false);
    const high: CommunityRole = {
      ...def,
      id: "admin",
      name: "Admin",
      isDefault: false,
      isManaged: false,
      priority: 80,
    };
    assert.equal(canEditRole(50, high).ok, false);
    const low: CommunityRole = { ...high, id: "low", priority: 10 };
    assert.equal(canEditRole(50, low).ok, true);
  });

  it("cannot grant missing bit", () => {
    assert.equal(canGrantBit(["VIEW_CHANNEL"], "BAN_MEMBERS"), false);
    assert.equal(canGrantBit(["ADMINISTRATOR"], "BAN_MEMBERS"), true);
  });
});

describe("moderation", () => {
  it("protects owner", () => {
    assert.equal(canModerateTarget(false, owner).ok, false);
    assert.equal(applyKick(owner, false).ok, false);
  });

  it("timeouts and kicks members", () => {
    const t = applyTimeout(member, true, "2099-01-01T00:00:00.000Z");
    assert.equal(t.ok, true);
    if (t.ok) assert.ok(t.member.mutedUntil);

    const k = applyKick(member, true);
    assert.equal(k.ok, true);
    if (k.ok) assert.equal(k.member.status, "LEFT");
  });

  it("ban/unban — unban leaves LEFT", () => {
    const bans: BanRecord[] = [];
    const b = applyBan(member, true, bans, "spam", null);
    assert.equal(b.ok, true);
    if (!b.ok) return;
    assert.equal(b.member.status, "BANNED");
    const u = applyUnban(b.ban, b.member);
    assert.equal(u.ok, true);
    if (u.ok && u.member) assert.equal(u.member.status, "LEFT");
  });

  it("rejects duplicate active ban", () => {
    const existing: BanRecord[] = [
      {
        id: "b1",
        communityId: "c",
        userId: member.id,
        displayName: member.displayName,
        handle: member.handle,
        status: "ACTIVE",
        reason: "x",
        createdAt: "2026-01-01T00:00:00.000Z",
        expiresAt: null,
      },
    ];
    assert.equal(applyBan(member, true, existing, "y", null).ok, false);
  });
});

describe("channel overrides", () => {
  it("DENY wins over base SEND", () => {
    const roles: CommunityRole[] = [
      {
        id: "everyone",
        communityId: "c",
        name: "@everyone",
        color: "#fff",
        priority: 0,
        isDefault: true,
        isManaged: true,
        allowBits: ["VIEW_CHANNEL", "SEND_MESSAGES"],
        denyBits: [],
        memberCountApprox: 1,
        version: 1,
      },
    ];
    const channel: ChannelNode = {
      id: "ch",
      communityId: "c",
      categoryId: null,
      name: "general",
      slug: "general",
      channelType: "TEXT",
      visibility: "INHERIT",
      topic: "",
      slowmodeSeconds: 0,
      nsfw: false,
      retentionDays: null,
      state: "ACTIVE",
      position: 1,
      unread: false,
      version: 1,
    };
    const eff = effectiveChannelPermissions({
      roles,
      member,
      channel,
      overrides: [
        {
          id: "o1",
          communityId: "c",
          channelId: "ch",
          principalType: "ROLE",
          principalId: "everyone",
          bits: { SEND_MESSAGES: "DENY" },
        },
      ],
    });
    assert.equal(eff.bits.has("SEND_MESSAGES"), false);
    assert.equal(eff.bits.has("VIEW_CHANNEL"), true);
  });
});
