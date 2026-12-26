/**
 * Run: node --test --experimental-strip-types src/lib/community/permissions.test.ts
 */
import assert from "node:assert/strict";
import { describe, it } from "node:test";

import type { ChannelNode, PermissionBit } from "../../data/community/types.ts";
import {
  ALL_PERMISSION_BITS,
  canPublishAnnouncement,
  canSendInChannel,
  canViewChannel,
  hasEffectiveCapability,
  hasPermissionBit,
  type Can,
} from "./permissions.ts";

function channel(
  overrides: Partial<ChannelNode> & Pick<ChannelNode, "id" | "channelType" | "visibility">,
): ChannelNode {
  return {
    communityId: "cw-x",
    categoryId: null,
    name: "x",
    slug: "x",
    topic: "",
    slowmodeSeconds: 0,
    nsfw: false,
    retentionDays: null,
    state: "ACTIVE",
    position: 1024,
    unread: false,
    version: 1,
    ...overrides,
  };
}

describe("ALL_PERMISSION_BITS order", () => {
  it("matches Go domain/role/bits.go §6 indices", () => {
    const expected = [
      "VIEW_CHANNEL",
      "READ_HISTORY",
      "SEND_MESSAGES",
      "SEND_IN_THREADS",
      "CREATE_THREADS",
      "ADD_REACTIONS",
      "ATTACH_FILES",
      "EMBED_LINKS",
      "MENTION_EVERYONE",
      "MANAGE_MESSAGES",
      "MANAGE_THREADS",
      "CREATE_INVITE",
      "MANAGE_INVITES",
      "CHANGE_NICKNAME",
      "MANAGE_NICKNAMES",
      "MODERATE_MEMBERS",
      "KICK_MEMBERS",
      "BAN_MEMBERS",
      "MANAGE_MEMBERS",
      "MANAGE_CHANNELS",
      "MANAGE_ROLES",
      "MANAGE_COMMUNITY",
      "VIEW_AUDIT_LOG",
      "START_LIVE",
      "ADMINISTRATOR",
      "CONNECT_VOICE",
      "SPEAK",
      "MUTE_MEMBERS",
      "DEAFEN_MEMBERS",
      "MOVE_MEMBERS",
      "STREAM",
      "SHARE_SCREEN",
      "PUBLISH_GLINTS",
      "MANAGE_GLINTS",
    ];
    assert.deepEqual(ALL_PERMISSION_BITS, expected);
    assert.equal(ALL_PERMISSION_BITS.indexOf("CREATE_INVITE"), 11);
    assert.equal(ALL_PERMISSION_BITS.indexOf("MODERATE_MEMBERS"), 15);
    assert.equal(ALL_PERMISSION_BITS.indexOf("ADMINISTRATOR"), 24);
  });
});

/** A caller holding exactly these bits (#15). */
function holding(...bits: PermissionBit[]): Can {
  return (bit) => hasPermissionBit(bits, bit);
}

describe("hasEffectiveCapability", () => {
  it("fails closed without bits", () => {
    assert.equal(hasEffectiveCapability(null, "SEND_MESSAGES"), false);
    assert.equal(hasEffectiveCapability([], "SEND_MESSAGES"), false);
  });

  it("ADMINISTRATOR grants every bit", () => {
    assert.equal(hasEffectiveCapability(["ADMINISTRATOR"], "MANAGE_CHANNELS"), true);
  });

  it("only listed bits are granted", () => {
    assert.equal(hasEffectiveCapability(["SEND_MESSAGES"], "SEND_MESSAGES"), true);
    assert.equal(hasEffectiveCapability(["SEND_MESSAGES"], "MANAGE_CHANNELS"), false);
  });
});

describe("channel visibility", () => {
  it("needs VIEW_CHANNEL", () => {
    const ch = channel({ id: "p", channelType: "TEXT", visibility: "INHERIT" });
    assert.equal(canViewChannel(holding("VIEW_CHANNEL"), ch), true);
    assert.equal(canViewChannel(holding("SEND_MESSAGES"), ch), false);
  });

  it("omits deleted", () => {
    const del = channel({ id: "d", channelType: "TEXT", visibility: "INHERIT", state: "DELETED" });
    assert.equal(canViewChannel(holding("ADMINISTRATOR", "VIEW_CHANNEL"), del), false);
  });
});

describe("announcement / send gates", () => {
  it("publishing announcements needs MANAGE_MESSAGES or ADMINISTRATOR", () => {
    assert.equal(canPublishAnnouncement(holding("SEND_MESSAGES")), false);
    assert.equal(canPublishAnnouncement(holding("MANAGE_MESSAGES")), true);
    assert.equal(canPublishAnnouncement(holding("ADMINISTRATOR")), true);
  });

  it("archived blocks send", () => {
    const arch = channel({ id: "a", channelType: "TEXT", visibility: "INHERIT", state: "ARCHIVED" });
    assert.equal(canSendInChannel(holding("VIEW_CHANNEL", "SEND_MESSAGES"), arch), false);
  });

  it("announcement channels need the publish right", () => {
    const ann = channel({ id: "n", channelType: "ANNOUNCEMENT", visibility: "INHERIT" });
    assert.equal(canSendInChannel(holding("VIEW_CHANNEL", "SEND_MESSAGES"), ann), false);
    assert.equal(canSendInChannel(holding("VIEW_CHANNEL", "MANAGE_MESSAGES"), ann), true);
  });
});
