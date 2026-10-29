/**
 * Run: node --test --experimental-strip-types src/lib/community/mappers.test.ts
 */
import assert from "node:assert/strict";
import { describe, it } from "node:test";
import { bitStringFromPermissionBits } from "./bitstring.ts";
import {
  banRecordToView,
  channelTreeToView,
  communityPreviewToWorld,
  createCommunityBodyFromDraft,
  createInviteBodyFromView,
  inviteDtoToView,
  inviteRedemptionDtoToView,
  memberListItemToView,
  myPermissionsToBits,
  overrideBitsToPutBody,
  overrideDtoToView,
  patchCommunityBodyFromDraft,
  roleDtoToView,
  roleViewToPatchBody,
} from "./mappers.ts";

// mappers.ts is a leaf (type-only imports); bitstring.ts is a leaf — both load under node:test.

describe("community mappers", () => {
  it("createCommunityBodyFromDraft maps draft fields", () => {
    const body = createCommunityBodyFromDraft({
      name: "Signal Lab",
      slug: "signal-lab",
      description: "demo",
      visibility: "PUBLIC",
      joinPolicy: "APPROVAL",
      coverPreview: null,
      iconPreview: null,
    });
    assert.equal(body.name, "Signal Lab");
    assert.equal(body.slug, "signal-lab");
    assert.equal(body.join_policy, "APPROVAL");
    assert.equal(body.description, "demo");
  });

  it("PATCH community includes rules", () => {
    const body = patchCommunityBodyFromDraft({
      name: "Lab",
      slug: "lab",
      description: "x",
      visibility: "PUBLIC",
      joinPolicy: "OPEN",
      rules: ["be kind"],
      coverImage: "",
      baseVersion: 3,
    });
    assert.equal(body.version, 3);
    assert.equal(body.name, "Lab");
    assert.deepEqual(body.rules, ["be kind"]);
  });

  it("maps #15 permissions bitstring", () => {
    const perms = bitStringFromPermissionBits(["VIEW_CHANNEL", "SEND_MESSAGES"]);
    assert.deepEqual(
      myPermissionsToBits({
        permissions: perms,
        policy_version: 1,
        roles_version: 1,
      }),
      ["VIEW_CHANNEL", "SEND_MESSAGES"],
    );
  });

  it("maps member list with ProfileRef overlay", () => {
    const view = memberListItemToView(
      {
        user_id: "u1",
        joined_at: "2026-01-01T00:00:00Z",
        role_ids: ["r1"],
        nickname: "Nick",
      },
      "c1",
      {
        profiles: { u1: { displayName: "Ada", handle: "ada", lettermark: "A" } },
        ownerUserId: "u1",
      },
    );
    assert.equal(view.id, "u1");
    assert.equal(view.displayName, "Ada");
    assert.equal(view.isOwner, true);
    assert.equal(view.nickname, "Nick");
  });

  it("round-trips role allow/deny bits", () => {
    const allow = bitStringFromPermissionBits(["VIEW_CHANNEL"]);
    const deny = bitStringFromPermissionBits(["SEND_MESSAGES"]);
    const view = roleDtoToView(
      {
        id: "r1",
        name: "Mod",
        priority: 10,
        allow_bits: allow,
        deny_bits: deny,
        is_default: false,
        is_managed: false,
        version: 2,
        color_hex: "#38bdf8",
      },
      "c1",
    );
    assert.deepEqual(view.allowBits, ["VIEW_CHANNEL"]);
    assert.deepEqual(view.denyBits, ["SEND_MESSAGES"]);
    const patch = roleViewToPatchBody(view);
    assert.equal(patch.allow_bits, allow);
    assert.equal(patch.deny_bits, deny);
  });

  it("channel tree sets unread false", () => {
    const { channels } = channelTreeToView(
      {
        categories: [{ id: "cat", name: "Text", position: 0, version: 1 }],
        channels: [
          {
            id: "ch1",
            name: "general",
            slug: "general",
            channel_type: "TEXT",
            visibility: "PUBLIC",
            position: 0,
            nsfw: false,
            state: "ACTIVE",
            permission_version: 1,
            category_id: "cat",
          },
        ],
      },
      "c1",
    );
    assert.equal(channels[0]!.unread, false);
    assert.equal(channels[0]!.permissionVersion, 1);
  });

  it("communityPreviewToWorld maps public channels", () => {
    const world = communityPreviewToWorld({
      id: "c1",
      slug: "signal-lab",
      name: "Signal Lab",
      description: "demo",
      visibility: "PUBLIC",
      join_policy: "OPEN",
      member_count: 10,
      state: "ACTIVE",
      policy_version: 1,
      categories: [
        {
          name: "General",
          position: 0,
          channels: [
            {
              id: "ch1",
              name: "lobby",
              slug: "lobby",
              channel_type: "TEXT",
              visibility: "PUBLIC",
              position: 0,
              nsfw: false,
            },
          ],
        },
      ],
    });
    assert.equal(world.id, "c1");
    assert.equal(world.publicChannels.length, 1);
    assert.equal(world.publicChannels[0]!.name, "lobby");
  });

  it("inviteRedemptionDtoToView uses soft labels", () => {
    const view = inviteRedemptionDtoToView(
      {
        id: "r1",
        invite_id: "i1",
        redeemer_user_id: "u1",
        redeemed_at: "2026-01-02T00:00:00Z",
      },
      "c1",
    );
    assert.equal(view.inviteId, "i1");
    assert.equal(view.communityId, "c1");
    assert.ok(view.redeemerDisplayName.length > 0);
  });

  it("override Partial ↔ bitstrings", () => {
    const body = overrideBitsToPutBody({
      VIEW_CHANNEL: "ALLOW",
      SEND_MESSAGES: "DENY",
      READ_HISTORY: "INHERIT",
    });
    const view = overrideDtoToView(
      {
        id: "o1",
        channel_id: "ch",
        principal_type: "ROLE",
        principal_id: "r1",
        allow_bits: body.allow_bits,
        deny_bits: body.deny_bits,
        priority: 0,
        version: 1,
      },
      "c1",
    );
    assert.equal(view.bits.VIEW_CHANNEL, "ALLOW");
    assert.equal(view.bits.SEND_MESSAGES, "DENY");
    assert.equal(view.bits.READ_HISTORY, undefined);
  });

  it("invite used_count → usesRemaining; expiresAt → expires_in", () => {
    const managed = inviteDtoToView({
      id: "i1",
      community_id: "c1",
      code_prefix: "AB12",
      created_by_user_id: "u1",
      used_count: 2,
      max_uses: 5,
      state: "ACTIVE",
      require_approval: false,
      created_at: "2026-01-01T00:00:00Z",
      updated_at: "2026-01-01T00:00:00Z",
      version: 1,
      expires_at: "2026-02-01T00:00:00Z",
    });
    assert.equal(managed.usesRemaining, 3);
    assert.equal(managed.creatorId, "u1");

    const now = new Date("2026-01-01T00:00:00Z");
    const create = createInviteBodyFromView({
      maxUses: 5,
      expiresAt: "2026-01-01T01:00:00Z",
      requireApproval: true,
      now,
    });
    assert.equal(create.expires_in, 3600);
    assert.equal(create.require_approval, true);
  });

  it("ban ends_at → expiresAt", () => {
    const ban = banRecordToView(
      {
        id: "b1",
        user_id: "u2",
        actor_user_id: "u1",
        starts_at: "2026-01-01T00:00:00Z",
        ends_at: "2026-01-08T00:00:00Z",
        status: "ACTIVE",
        version: 1,
        reason: "spam",
      },
      "c1",
      { u2: { displayName: "Bob", handle: "bob" } },
    );
    assert.equal(ban.expiresAt, "2026-01-08T00:00:00Z");
    assert.equal(ban.displayName, "Bob");
  });
});
