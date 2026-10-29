/**
 * Run: node --test --experimental-strip-types src/lib/community/permissions.test.ts
 */
import assert from "node:assert/strict";
import { describe, it } from "node:test";

import type { ChannelNode } from "../../data/community/types.ts";
import {
  ALL_PERMISSION_BITS,
  canPublishAnnouncement,
  canSendInChannel,
  canViewChannel,
  hasCapability,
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
    ];
    assert.deepEqual(ALL_PERMISSION_BITS, expected);
    assert.equal(ALL_PERMISSION_BITS.indexOf("CREATE_INVITE"), 11);
    assert.equal(ALL_PERMISSION_BITS.indexOf("MODERATE_MEMBERS"), 15);
    assert.equal(ALL_PERMISSION_BITS.indexOf("ADMINISTRATOR"), 24);
  });
});

describe("hasCapability", () => {
  it("owner has manage; member does not", () => {
    assert.equal(hasCapability("owner", "MANAGE_CHANNELS"), true);
    assert.equal(hasCapability("member", "MANAGE_CHANNELS"), false);
  });

  it("restricted cannot send", () => {
    assert.equal(hasCapability("restricted", "SEND_MESSAGES"), false);
  });
});

describe("channel visibility", () => {
  it("hides private from members", () => {
    const priv = channel({
      id: "p",
      channelType: "TEXT",
      visibility: "PRIVATE",
    });
    assert.equal(canViewChannel("member", priv), false);
    assert.equal(canViewChannel("moderator", priv), true);
  });

  it("omits deleted", () => {
    const del = channel({
      id: "d",
      channelType: "TEXT",
      visibility: "INHERIT",
      state: "DELETED",
    });
    assert.equal(canViewChannel("owner", del), false);
  });
});

describe("announcement / send gates", () => {
  it("member cannot publish announcements", () => {
    assert.equal(canPublishAnnouncement("member"), false);
    assert.equal(canPublishAnnouncement("moderator"), true);
  });

  it("archived blocks send", () => {
    const arch = channel({
      id: "a",
      channelType: "TEXT",
      visibility: "INHERIT",
      state: "ARCHIVED",
    });
    assert.equal(canSendInChannel("member", arch), false);
  });
});
