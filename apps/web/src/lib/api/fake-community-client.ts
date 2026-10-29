/**
 * Fixture-backed CommunityClient for offline / node:test.
 * Not a substitute for Community Service authz.
 */

import { COMMUNITY_WORLDS } from "@/data/community/fixtures";
import { initialPeopleBundle } from "@/data/community/people-fixtures";
import { initialWorkspaceBundle } from "@/data/community/workspace-fixtures";
import type { CommunityClient } from "@/lib/api/community-client";
import { IdentityApiError } from "@/lib/api/errors";
import type {
  ChannelOverrideDto,
  ChannelTreeDto,
  CommunityHeaderDto,
  CommunityPreviewDto,
  CursorListDto,
  DiscoverCommunityItemDto,
  MemberListItemDto,
  MyCommunityItemDto,
  MyPermissionsDto,
  RoleDto,
} from "@/lib/api/community-types";
import { bitStringFromPermissionBits } from "@/lib/community/bitstring";
import { ALL_PERMISSION_BITS } from "@/lib/community/permissions";

function findWorld(idOrSlug: string) {
  return (
    COMMUNITY_WORLDS.find((w) => w.id === idOrSlug || w.slug === idOrSlug) ??
    null
  );
}

function headerFromWorld(w: (typeof COMMUNITY_WORLDS)[number]): CommunityHeaderDto {
  const now = "2026-01-01T00:00:00Z";
  return {
    id: w.id,
    owner_user_id: "00000000-0000-7000-8000-000000000001",
    slug: w.slug,
    name: w.name,
    description: w.description,
    visibility: w.visibility,
    join_policy: w.joinPolicy,
    member_count: w.memberCount,
    member_limit: w.memberLimit,
    state: "ACTIVE",
    policy_version: 1,
    version: 1,
    created_at: now,
    updated_at: now,
    is_member: true,
    is_owner: true,
    permissions: bitStringFromPermissionBits([...ALL_PERMISSION_BITS]),
  };
}

export const fakeCommunityClient: CommunityClient = {
  async getHeader(_token, idOrSlug) {
    const w = findWorld(idOrSlug);
    if (!w) {
      throw new IdentityApiError(404, "NOT_FOUND", "community not found");
    }
    return headerFromWorld(w);
  },

  async getCommunityPreview(_token, idOrSlug) {
    const w = findWorld(idOrSlug);
    if (!w) {
      throw new IdentityApiError(404, "NOT_FOUND", "community not found");
    }
    return {
      id: w.id,
      slug: w.slug,
      name: w.name,
      description: w.description,
      visibility: w.visibility,
      join_policy: w.joinPolicy,
      member_count: w.memberCount,
      state: "ACTIVE",
      policy_version: 1,
      categories: [
        {
          name: "Public",
          position: 0,
          channels: w.publicChannels.map((ch, i) => ({
            id: ch.id,
            name: ch.name,
            slug: ch.slug,
            channel_type: ch.channelType,
            visibility: "PUBLIC",
            position: i,
            nsfw: false,
          })),
        },
      ],
    } satisfies CommunityPreviewDto;
  },

  async getMyPermissions(_token, communityId) {
    const w = findWorld(communityId);
    if (!w) {
      throw new IdentityApiError(404, "NOT_FOUND", "community not found");
    }
    return {
      permissions: bitStringFromPermissionBits([...ALL_PERMISSION_BITS]),
      policy_version: 1,
      roles_version: 1,
    } satisfies MyPermissionsDto;
  },

  async listChannels(_token, communityId) {
    const bundle = initialWorkspaceBundle(communityId);
    if (!bundle) {
      throw new IdentityApiError(404, "NOT_FOUND", "community not found");
    }
    const tree: ChannelTreeDto = {
      categories: bundle.categories.map((c) => ({
        id: c.id,
        name: c.name,
        position: c.position,
        version: c.version ?? 1,
      })),
      channels: bundle.channels.map((ch) => ({
        id: ch.id,
        name: ch.name,
        slug: ch.slug,
        channel_type: ch.channelType,
        visibility: ch.visibility === "INHERIT" ? "PUBLIC" : ch.visibility,
        position: ch.position,
        nsfw: ch.nsfw,
        state: ch.state,
        permission_version: ch.permissionVersion ?? 1,
        category_id: ch.categoryId,
        topic: ch.topic || null,
      })),
    };
    return tree;
  },

  async listMembers(_token, communityId, opts) {
    const people = initialPeopleBundle(communityId);
    if (!people) {
      throw new IdentityApiError(404, "NOT_FOUND", "community not found");
    }
    const limit = opts?.limit ?? 50;
    const items: MemberListItemDto[] = people.members
      .filter((m) => m.status === "ACTIVE")
      .slice(0, limit)
      .map((m) => ({
        user_id: m.id,
        joined_at: m.joinedAt,
        role_ids: m.roleIds,
        nickname: m.nickname,
        muted_until: m.mutedUntil,
      }));
    return { items } satisfies CursorListDto<MemberListItemDto>;
  },

  async getMember(_token, communityId, userId) {
    const people = initialPeopleBundle(communityId);
    const m = people?.members.find((x) => x.id === userId);
    if (!m) throw new IdentityApiError(404, "NOT_FOUND", "member not found");
    return {
      user_id: m.id,
      joined_at: m.joinedAt,
      status: m.status,
      version: 1,
      role_ids: m.roleIds,
      nickname: m.nickname,
      muted_until: m.mutedUntil,
    };
  },

  async listMyCommunities() {
    const items: MyCommunityItemDto[] = COMMUNITY_WORLDS.filter(
      (w) => w.id === "cw-signal-lab",
    ).map((w) => ({
      id: w.id,
      slug: w.slug,
      name: w.name,
      member_count: w.memberCount,
      joined_at: "2025-01-10T10:00:00.000Z",
    }));
    return { items };
  },

  async discover(_token, opts) {
    const limit = opts?.limit ?? 20;
    const items: DiscoverCommunityItemDto[] = COMMUNITY_WORLDS.filter(
      (w) => w.visibility === "PUBLIC",
    )
      .slice(0, limit)
      .map((w) => ({
        id: w.id,
        slug: w.slug,
        name: w.name,
        member_count: w.memberCount,
        created_at: "2025-01-01T00:00:00.000Z",
      }));
    return { items };
  },

  async listRoles(_token, communityId) {
    const people = initialPeopleBundle(communityId);
    if (!people) {
      throw new IdentityApiError(404, "NOT_FOUND", "community not found");
    }
    const items: RoleDto[] = people.roles.map((r) => ({
      id: r.id,
      name: r.name,
      priority: r.priority,
      allow_bits: bitStringFromPermissionBits(r.allowBits),
      deny_bits: bitStringFromPermissionBits(r.denyBits),
      is_default: r.isDefault,
      is_managed: r.isManaged,
      version: r.version,
      color_hex: r.color,
    }));
    return { items };
  },

  async checkSlug(_token, slug) {
    const taken = COMMUNITY_WORLDS.some(
      (w) => w.slug.toLowerCase() === slug.trim().toLowerCase(),
    );
    return { available: !taken, normalized: slug.trim().toLowerCase() };
  },

  async createCommunity(_token, body) {
    const id = `cw-demo-${Math.random().toString(36).slice(2, 8)}`;
    return {
      id,
      slug: body.slug,
      name: body.name,
      visibility: body.visibility,
      join_policy: body.join_policy,
      member_count: 1,
      version: 1,
      created_at: new Date().toISOString(),
      general_id: `${id}-general`,
      announcements_id: `${id}-announce`,
    };
  },

  async joinCommunity(_token, communityId) {
    const w = findWorld(communityId);
    if (!w) throw new IdentityApiError(404, "NOT_FOUND", "community not found");
    return {
      membership_id: `mem-${communityId}`,
      status: w.joinPolicy === "APPROVAL" ? "PENDING" : "ACTIVE",
      member_count: w.memberCount + (w.joinPolicy === "APPROVAL" ? 0 : 1),
    };
  },

  async leaveCommunity() {},

  async requestUploadUrl(_token, _communityId, body) {
    return {
      object_key: `fake/${body.asset_kind}/${Date.now()}`,
      upload_url: "http://localhost:4566/fake-put",
      expires_in: 900,
      max_bytes: body.size,
      content_type: body.content_type,
      method: "PUT",
    };
  },

  async createCategory(_token, _communityId, body) {
    return {
      id: `cat-${Math.random().toString(36).slice(2, 8)}`,
      name: body.name,
      position: 0,
      version: 1,
    };
  },
  async patchCategory(_token, _c, categoryId, body, ver) {
    return {
      id: categoryId,
      name: body.name ?? "Category",
      position: 0,
      version: ver + 1,
    };
  },
  async archiveCategory() {},

  async createChannel(_token, communityId, body) {
    return {
      id: `ch-${Math.random().toString(36).slice(2, 8)}`,
      community_id: communityId,
      name: body.name,
      slug: body.slug ?? body.name.toLowerCase().replace(/\s+/g, "-"),
      channel_type: body.channel_type,
      visibility: body.visibility ?? "INHERIT",
      position: 0,
      nsfw: body.nsfw ?? false,
      state: "ACTIVE",
      permission_version: 1,
      version: 1,
      category_id: body.category_id ?? null,
      topic: body.topic ?? null,
      slowmode_seconds: body.slowmode_seconds ?? null,
    };
  },
  async getChannel(_token, channelId) {
    return {
      id: channelId,
      community_id: "cw-signal-lab",
      name: "general",
      slug: "general",
      channel_type: "TEXT",
      visibility: "INHERIT",
      position: 0,
      nsfw: false,
      state: "ACTIVE",
      permission_version: 1,
      version: 1,
      category_id: null,
    };
  },
  async patchChannel(_token, channelId, body, ver) {
    const base = await fakeCommunityClient.getChannel("", channelId);
    return {
      ...base,
      name: body.name ?? base.name,
      slug: body.slug ?? base.slug,
      topic: body.topic ?? base.topic,
      version: ver + 1,
    };
  },
  async moveChannel(_token, channelId, body, ver) {
    const base = await fakeCommunityClient.getChannel("", channelId);
    return {
      ...base,
      category_id: body.category_id ?? base.category_id,
      version: ver + 1,
    };
  },
  async archiveChannel(_token, channelId, ver = 1) {
    const base = await fakeCommunityClient.getChannel("", channelId);
    return { ...base, state: "ARCHIVED", version: ver + 1 };
  },
  async restoreChannel(_token, channelId, ver) {
    const base = await fakeCommunityClient.getChannel("", channelId);
    return { ...base, state: "ACTIVE", version: ver + 1 };
  },
  async deleteChannel() {},

  async patchCommunity(_token, communityId, body) {
    const w = findWorld(communityId);
    if (!w) throw new IdentityApiError(404, "NOT_FOUND", "community not found");
    const h = headerFromWorld(w);
    return {
      ...h,
      name: body.name ?? h.name,
      description: body.description ?? h.description,
      visibility: body.visibility ?? h.visibility,
      join_policy: body.join_policy ?? h.join_policy,
      version: body.version + 1,
    };
  },

  async archiveCommunity(_token, communityId, body) {
    const h = await this.getHeader(_token, communityId);
    return { ...h, state: "ARCHIVED", version: body.version + 1 };
  },

  async restoreCommunity(_token, communityId, body) {
    const h = await this.getHeader(_token, communityId);
    return { ...h, state: "ACTIVE", version: body.version + 1 };
  },

  async deleteCommunity() {
    /* no-op fake */
  },

  async createRole(_token, communityId, body) {
    return {
      id: `role-demo-${Math.random().toString(36).slice(2, 6)}`,
      name: body.name,
      priority: body.priority ?? 10,
      allow_bits: body.allow_bits ?? bitStringFromPermissionBits([]),
      deny_bits: body.deny_bits ?? bitStringFromPermissionBits([]),
      is_default: false,
      is_managed: false,
      version: 1,
      color_hex: body.color_hex ?? "#94a3b8",
    };
  },

  async patchRole(_token, communityId, roleId, body) {
    const roles = await this.listRoles(_token, communityId);
    const cur = roles.items.find((r) => r.id === roleId);
    if (!cur) throw new IdentityApiError(404, "NOT_FOUND", "role not found");
    return {
      ...cur,
      name: body.name ?? cur.name,
      priority: body.priority ?? cur.priority,
      allow_bits: body.allow_bits ?? cur.allow_bits,
      deny_bits: body.deny_bits ?? cur.deny_bits,
      color_hex: body.color_hex ?? cur.color_hex,
      version: body.version + 1,
    };
  },

  async deleteRole() {},
  async reorderRoles() {},
  async grantRole() {
    return { created: true };
  },
  async revokeRole() {},

  async listRoleMembers() {
    return { items: [] };
  },

  async listJoinRequests() {
    return { items: [] };
  },
  async approveJoinRequest(_t, communityId, userId) {
    return {
      membership_id: `mem-${userId}`,
      status: "ACTIVE",
      member_count: 1,
    };
  },
  async rejectJoinRequest(_t, _c, userId) {
    return {
      membership_id: `mem-${userId}`,
      status: "LEFT",
      member_count: 0,
    };
  },

  async kickMember() {},
  async banMember(_t, _c, userId, body) {
    return {
      id: `ban-${userId}`,
      user_id: userId,
      actor_user_id: "00000000-0000-7000-8000-000000000001",
      starts_at: new Date().toISOString(),
      reason: body?.reason ?? null,
      status: "ACTIVE",
      version: 1,
    };
  },
  async unbanMember() {},
  async listBans() {
    return { items: [] };
  },
  async patchMember(_t, _c, userId, body) {
    return {
      user_id: userId,
      joined_at: "2026-01-01T00:00:00Z",
      status: "ACTIVE",
      version: body.version + 1,
      role_ids: [],
      nickname: body.nickname ?? null,
      muted_until: body.muted_until ?? null,
    };
  },

  async listOverrides() {
    return { items: [] as ChannelOverrideDto[] };
  },
  async putOverride(_t, channelId, principalType, principalId, body) {
    return {
      id: `ovr-${principalId.slice(0, 8)}`,
      channel_id: channelId,
      principal_type: principalType,
      principal_id: principalId,
      allow_bits: body.allow_bits,
      deny_bits: body.deny_bits,
      priority: 0,
      version: 1,
    } satisfies ChannelOverrideDto;
  },
  async deleteOverride() {},

  async listInvites() {
    return { items: [] };
  },
  async createInvite(_t, communityId, body) {
    return {
      id: `inv-${Math.random().toString(36).slice(2, 8)}`,
      community_id: communityId,
      code_prefix: "FAKE",
      created_by_user_id: "00000000-0000-7000-8000-000000000001",
      used_count: 0,
      max_uses: body.max_uses ?? null,
      state: "ACTIVE",
      require_approval: body.require_approval ?? false,
      created_at: new Date().toISOString(),
      updated_at: new Date().toISOString(),
      version: 1,
      code: "FAKECODE123",
    };
  },
  async revokeInvite(_t, communityId, inviteId, ver) {
    return {
      id: inviteId,
      community_id: communityId,
      code_prefix: "FAKE",
      created_by_user_id: "00000000-0000-7000-8000-000000000001",
      used_count: 0,
      state: "REVOKED",
      require_approval: false,
      created_at: new Date().toISOString(),
      updated_at: new Date().toISOString(),
      version: ver + 1,
    };
  },
  async previewInvite(code) {
    return {
      invite_id: "inv-preview",
      community_id: "cw-signal-lab",
      name: "Signal Lab",
      slug: "signal-lab",
      member_count: 1284,
      visibility: "PUBLIC",
      join_policy: "OPEN",
      require_approval: false,
    };
  },
  async redeemInvite(_t, _code) {
    return {
      membership_id: "mem-redeem",
      status: "ACTIVE",
      member_count: 1285,
      community_id: "cw-signal-lab",
    };
  },
  async listRedemptions() {
    return { items: [] };
  },

  async createOwnershipTransfer(_t, communityId, body) {
    return {
      id: `xfer-${Math.random().toString(36).slice(2, 8)}`,
      community_id: communityId,
      from_user_id: "00000000-0000-7000-8000-000000000001",
      to_user_id: body.to_user_id,
      state: "PENDING",
      expires_at: new Date(Date.now() + 7 * 864e5).toISOString(),
      request_id: crypto.randomUUID(),
      created_at: new Date().toISOString(),
      updated_at: new Date().toISOString(),
      version: 1,
    };
  },
  async getPendingOwnershipTransfer() {
    return null;
  },
  async acceptOwnershipTransfer(_t, transferId) {
    return {
      id: transferId,
      community_id: "cw-signal-lab",
      from_user_id: "00000000-0000-7000-8000-000000000001",
      to_user_id: "00000000-0000-7000-8000-000000000002",
      state: "ACCEPTED",
      expires_at: new Date().toISOString(),
      request_id: crypto.randomUUID(),
      created_at: new Date().toISOString(),
      updated_at: new Date().toISOString(),
      version: 2,
      accepted_at: new Date().toISOString(),
    };
  },
  async cancelOwnershipTransfer(_t, transferId) {
    return {
      id: transferId,
      community_id: "cw-signal-lab",
      from_user_id: "00000000-0000-7000-8000-000000000001",
      to_user_id: "00000000-0000-7000-8000-000000000002",
      state: "CANCELLED",
      expires_at: new Date().toISOString(),
      request_id: crypto.randomUUID(),
      created_at: new Date().toISOString(),
      updated_at: new Date().toISOString(),
      version: 2,
    };
  },

  async listAuditLog() {
    return { items: [] };
  },
};
