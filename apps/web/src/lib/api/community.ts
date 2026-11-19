import { api } from "@/lib/axios";
import type {
  CommunityClient,
  SlugAvailabilityDto,
} from "@/lib/api/community-client";
import { IdentityApiError, normalizeApiError } from "@/lib/api/errors";
import type {
  AuditLogItemDto,
  BanBodyDto,
  BanRecordDto,
  CategoryDto,
  ChannelDetailDto,
  ChannelOverrideDto,
  ChannelTreeDto,
  CommunityHeaderDto,
  CommunityPreviewDto,
  CommunityVersionBodyDto,
  CreateCategoryBodyDto,
  CreateChannelBodyDto,
  CreateCommunityBodyDto,
  CreateCommunityResponseDto,
  CreateInviteBodyDto,
  CreateOwnershipTransferBodyDto,
  CreateRoleBodyDto,
  CursorListDto,
  DiscoverCommunityItemDto,
  GrantRoleBodyDto,
  InviteDto,
  InvitePreviewDto,
  InviteRedemptionItemDto,
  JoinCommunityResponseDto,
  JoinRequestItemDto,
  MemberCardDto,
  MemberListItemDto,
  MoveChannelBodyDto,
  MyCommunityItemDto,
  MyPermissionsDto,
  OwnershipTransferDto,
  PatchCategoryBodyDto,
  PatchChannelBodyDto,
  PatchCommunityBodyDto,
  PatchMemberBodyDto,
  PatchRoleBodyDto,
  PutOverrideBodyDto,
  RedeemInviteResponseDto,
  ReorderRolesBodyDto,
  RoleDto,
  RoleMemberItemDto,
  UploadUrlBodyDto,
  UploadUrlResponseDto,
} from "@/lib/api/community-types";

export type { CommunityClient, SlugAvailabilityDto } from "@/lib/api/community-client";
export type * from "@/lib/api/community-types";

async function unwrap<T>(fn: () => Promise<{ data: T }>): Promise<T> {
  try {
    const res = await fn();
    return res.data;
  } catch (err) {
    throw normalizeApiError(err);
  }
}

async function unwrapEmpty(fn: () => Promise<unknown>): Promise<void> {
  try {
    await fn();
  } catch (err) {
    throw normalizeApiError(err);
  }
}

/**
 * Calls go through the same-origin BFF gateway, which attaches the session's
 * access token server-side; the browser sends no Authorization header.
 * `accessToken` is kept in the signatures for the CommunityClient interface.
 */
function authHeaders(accessToken: string, extra?: Record<string, string>) {
  void accessToken; // kept for the CommunityClient signature
  return { ...extra };
}

function cid(id: string) {
  return encodeURIComponent(id);
}

function base(communityId: string) {
  return `/community/v1/communities/${cid(communityId)}`;
}

export async function getCommunityHeader(accessToken: string, idOrSlug: string) {
  return unwrap(() =>
    api.get<CommunityHeaderDto>(`/community/v1/communities/${cid(idOrSlug)}`, {
      headers: authHeaders(accessToken),
    }),
  );
}

/** Guest-capable (#8). Pass empty accessToken for unauthenticated preview. */
export async function getCommunityPreview(
  accessToken: string,
  idOrSlug: string,
) {
  return unwrap(() =>
    api.get<CommunityPreviewDto>(
      `/community/v1/communities/${cid(idOrSlug)}/preview`,
      { headers: authHeaders(accessToken) },
    ),
  );
}

export async function getMyPermissions(
  accessToken: string,
  communityId: string,
  channelId?: string,
) {
  return unwrap(() =>
    api.get<MyPermissionsDto>(`${base(communityId)}/me/permissions`, {
      headers: authHeaders(accessToken),
      params: channelId ? { channel_id: channelId } : undefined,
    }),
  );
}

export async function listChannels(accessToken: string, communityId: string) {
  return unwrap(() =>
    api.get<ChannelTreeDto>(`${base(communityId)}/channels`, {
      headers: authHeaders(accessToken),
    }),
  );
}

export async function listMembers(
  accessToken: string,
  communityId: string,
  opts?: { limit?: number; cursor?: string },
) {
  return unwrap(() =>
    api.get<CursorListDto<MemberListItemDto>>(`${base(communityId)}/members`, {
      headers: authHeaders(accessToken),
      params: { limit: opts?.limit, cursor: opts?.cursor || undefined },
    }),
  );
}

export async function getMember(
  accessToken: string,
  communityId: string,
  userId: string,
) {
  return unwrap(() =>
    api.get<MemberCardDto>(
      `${base(communityId)}/members/${cid(userId)}`,
      { headers: authHeaders(accessToken) },
    ),
  );
}

export async function listMyCommunities(accessToken: string) {
  return unwrap(() =>
    api.get<{ items: MyCommunityItemDto[] }>("/community/v1/me/communities", {
      headers: authHeaders(accessToken),
    }),
  );
}

/** Guest-capable (#7). Pass empty accessToken for unauthenticated discover. */
export async function discoverCommunities(
  accessToken: string,
  opts?: { limit?: number; cursor?: string },
) {
  return unwrap(() =>
    api.get<CursorListDto<DiscoverCommunityItemDto>>(
      "/community/v1/communities/discover",
      {
        headers: authHeaders(accessToken),
        params: { limit: opts?.limit, cursor: opts?.cursor || undefined },
      },
    ),
  );
}

export async function listRoles(accessToken: string, communityId: string) {
  return unwrap(() =>
    api.get<{ items: RoleDto[] }>(`${base(communityId)}/roles`, {
      headers: authHeaders(accessToken),
    }),
  );
}

export async function listRoleMembers(
  accessToken: string,
  communityId: string,
  roleId: string,
  opts?: { limit?: number; cursor?: string },
) {
  return unwrap(() =>
    api.get<CursorListDto<RoleMemberItemDto>>(
      `${base(communityId)}/roles/${cid(roleId)}/members`,
      {
        headers: authHeaders(accessToken),
        params: {
          limit: opts?.limit,
          cursor: opts?.cursor || undefined,
        },
      },
    ),
  );
}

export async function checkSlug(accessToken: string, slug: string) {
  return unwrap(() =>
    api.get<SlugAvailabilityDto>("/community/v1/communities/slug-availability", {
      headers: authHeaders(accessToken),
      params: { slug },
    }),
  );
}

export async function createCommunity(
  accessToken: string,
  body: CreateCommunityBodyDto,
  idempotencyKey?: string,
) {
  return unwrap(() =>
    api.post<CreateCommunityResponseDto>("/community/v1/communities", body, {
      headers: authHeaders(
        accessToken,
        idempotencyKey ? { "Idempotency-Key": idempotencyKey } : undefined,
      ),
    }),
  );
}

export async function joinCommunity(
  accessToken: string,
  communityId: string,
  idempotencyKey?: string,
) {
  return unwrap(() =>
    api.post<JoinCommunityResponseDto>(`${base(communityId)}/join`, {}, {
      headers: authHeaders(
        accessToken,
        idempotencyKey ? { "Idempotency-Key": idempotencyKey } : undefined,
      ),
    }),
  );
}

export async function leaveCommunity(
  accessToken: string,
  communityId: string,
) {
  return unwrapEmpty(() =>
    api.post(`${base(communityId)}/leave`, {}, {
      headers: authHeaders(accessToken),
    }),
  );
}

export async function requestUploadUrl(
  accessToken: string,
  communityId: string,
  body: UploadUrlBodyDto,
) {
  return unwrap(() =>
    api.post<UploadUrlResponseDto>(
      `${base(communityId)}/assets/upload-url`,
      body,
      { headers: authHeaders(accessToken) },
    ),
  );
}

export async function createCategory(
  accessToken: string,
  communityId: string,
  body: CreateCategoryBodyDto,
) {
  return unwrap(() =>
    api.post<CategoryDto>(`${base(communityId)}/categories`, body, {
      headers: authHeaders(accessToken),
    }),
  );
}

export async function patchCategory(
  accessToken: string,
  communityId: string,
  categoryId: string,
  body: PatchCategoryBodyDto,
  ifMatchVersion: number,
) {
  return unwrap(() =>
    api.patch<CategoryDto>(
      `${base(communityId)}/categories/${cid(categoryId)}`,
      body,
      {
        headers: authHeaders(accessToken, {
          "If-Match": `"${ifMatchVersion}"`,
        }),
      },
    ),
  );
}

export async function archiveCategory(
  accessToken: string,
  communityId: string,
  categoryId: string,
) {
  return unwrapEmpty(() =>
    api.delete(`${base(communityId)}/categories/${cid(categoryId)}`, {
      headers: authHeaders(accessToken),
    }),
  );
}

export async function createChannel(
  accessToken: string,
  communityId: string,
  body: CreateChannelBodyDto,
) {
  return unwrap(() =>
    api.post<ChannelDetailDto>(`${base(communityId)}/channels`, body, {
      headers: authHeaders(accessToken),
    }),
  );
}

export async function getChannel(accessToken: string, channelId: string) {
  return unwrap(() =>
    api.get<ChannelDetailDto>(`/community/v1/channels/${cid(channelId)}`, {
      headers: authHeaders(accessToken),
    }),
  );
}

export async function patchChannel(
  accessToken: string,
  channelId: string,
  body: PatchChannelBodyDto,
  ifMatchVersion: number,
) {
  return unwrap(() =>
    api.patch<ChannelDetailDto>(
      `/community/v1/channels/${cid(channelId)}`,
      body,
      {
        headers: authHeaders(accessToken, {
          "If-Match": `"${ifMatchVersion}"`,
        }),
      },
    ),
  );
}

export async function moveChannel(
  accessToken: string,
  channelId: string,
  body: MoveChannelBodyDto,
  ifMatchVersion: number,
) {
  return unwrap(() =>
    api.post<ChannelDetailDto>(
      `/community/v1/channels/${cid(channelId)}/move`,
      body,
      {
        headers: authHeaders(accessToken, {
          "If-Match": `"${ifMatchVersion}"`,
        }),
      },
    ),
  );
}

export async function archiveChannel(
  accessToken: string,
  channelId: string,
  ifMatchVersion?: number,
) {
  return unwrap(() =>
    api.post<ChannelDetailDto>(
      `/community/v1/channels/${cid(channelId)}/archive`,
      {},
      {
        headers: authHeaders(
          accessToken,
          ifMatchVersion != null
            ? { "If-Match": `"${ifMatchVersion}"` }
            : undefined,
        ),
      },
    ),
  );
}

export async function restoreChannel(
  accessToken: string,
  channelId: string,
  ifMatchVersion: number,
) {
  return unwrap(() =>
    api.post<ChannelDetailDto>(
      `/community/v1/channels/${cid(channelId)}/restore`,
      {},
      {
        headers: authHeaders(accessToken, {
          "If-Match": `"${ifMatchVersion}"`,
        }),
      },
    ),
  );
}

export async function deleteChannel(
  accessToken: string,
  channelId: string,
  ifMatchVersion?: number,
) {
  return unwrapEmpty(() =>
    api.delete(`/community/v1/channels/${cid(channelId)}`, {
      headers: authHeaders(
        accessToken,
        ifMatchVersion != null
          ? { "If-Match": `"${ifMatchVersion}"` }
          : undefined,
      ),
    }),
  );
}

export async function listOverrides(accessToken: string, channelId: string) {
  return unwrap(() =>
    api.get<{ items: ChannelOverrideDto[] }>(
      `/community/v1/channels/${cid(channelId)}/permission-overrides`,
      { headers: authHeaders(accessToken) },
    ),
  );
}

export async function putOverride(
  accessToken: string,
  channelId: string,
  principalType: "ROLE" | "MEMBER",
  principalId: string,
  body: PutOverrideBodyDto,
) {
  return unwrap(() =>
    api.put<ChannelOverrideDto>(
      `/community/v1/channels/${cid(channelId)}/permission-overrides/${cid(principalType)}/${cid(principalId)}`,
      body,
      { headers: authHeaders(accessToken) },
    ),
  );
}

export async function deleteOverride(
  accessToken: string,
  channelId: string,
  principalType: "ROLE" | "MEMBER",
  principalId: string,
) {
  return unwrapEmpty(() =>
    api.delete(
      `/community/v1/channels/${cid(channelId)}/permission-overrides/${cid(principalType)}/${cid(principalId)}`,
      { headers: authHeaders(accessToken) },
    ),
  );
}

export async function patchCommunity(
  accessToken: string,
  communityId: string,
  body: PatchCommunityBodyDto,
) {
  return unwrap(() =>
    api.patch<CommunityHeaderDto>(base(communityId), body, {
      headers: authHeaders(accessToken, {
        "If-Match": `"${body.version}"`,
      }),
    }),
  );
}

export async function archiveCommunity(
  accessToken: string,
  communityId: string,
  body: CommunityVersionBodyDto,
) {
  return unwrap(() =>
    api.post<CommunityHeaderDto>(`${base(communityId)}/archive`, body, {
      headers: authHeaders(accessToken, { "If-Match": `"${body.version}"` }),
    }),
  );
}

export async function restoreCommunity(
  accessToken: string,
  communityId: string,
  body: CommunityVersionBodyDto,
) {
  return unwrap(() =>
    api.post<CommunityHeaderDto>(`${base(communityId)}/restore`, body, {
      headers: authHeaders(accessToken, { "If-Match": `"${body.version}"` }),
    }),
  );
}

export async function deleteCommunity(
  accessToken: string,
  communityId: string,
  body: CommunityVersionBodyDto,
) {
  return unwrapEmpty(() =>
    api.delete(base(communityId), {
      data: body,
      headers: authHeaders(accessToken, { "If-Match": `"${body.version}"` }),
    }),
  );
}

export async function createRole(
  accessToken: string,
  communityId: string,
  body: CreateRoleBodyDto,
) {
  return unwrap(() =>
    api.post<RoleDto>(`${base(communityId)}/roles`, body, {
      headers: authHeaders(accessToken),
    }),
  );
}

export async function patchRole(
  accessToken: string,
  communityId: string,
  roleId: string,
  body: PatchRoleBodyDto,
) {
  return unwrap(() =>
    api.patch<RoleDto>(`${base(communityId)}/roles/${cid(roleId)}`, body, {
      headers: authHeaders(accessToken, { "If-Match": `"${body.version}"` }),
    }),
  );
}

export async function deleteRole(
  accessToken: string,
  communityId: string,
  roleId: string,
  ifMatchVersion: number,
) {
  return unwrapEmpty(() =>
    api.delete(`${base(communityId)}/roles/${cid(roleId)}`, {
      headers: authHeaders(accessToken, {
        "If-Match": `"${ifMatchVersion}"`,
      }),
    }),
  );
}

export async function reorderRoles(
  accessToken: string,
  communityId: string,
  body: ReorderRolesBodyDto,
) {
  return unwrapEmpty(() =>
    api.patch(`${base(communityId)}/roles/order`, body, {
      headers: authHeaders(accessToken),
    }),
  );
}

export async function grantRole(
  accessToken: string,
  communityId: string,
  userId: string,
  roleId: string,
  body?: GrantRoleBodyDto,
) {
  return unwrap(() =>
    api.put<{ created: boolean }>(
      `${base(communityId)}/members/${cid(userId)}/roles/${cid(roleId)}`,
      body ?? {},
      { headers: authHeaders(accessToken) },
    ),
  );
}

export async function revokeRole(
  accessToken: string,
  communityId: string,
  userId: string,
  roleId: string,
) {
  return unwrapEmpty(() =>
    api.delete(
      `${base(communityId)}/members/${cid(userId)}/roles/${cid(roleId)}`,
      { headers: authHeaders(accessToken) },
    ),
  );
}

export async function listJoinRequests(
  accessToken: string,
  communityId: string,
  opts?: { limit?: number; cursor?: string },
) {
  return unwrap(() =>
    api.get<CursorListDto<JoinRequestItemDto>>(
      `${base(communityId)}/join-requests`,
      {
        headers: authHeaders(accessToken),
        params: { limit: opts?.limit, cursor: opts?.cursor || undefined },
      },
    ),
  );
}

export async function approveJoinRequest(
  accessToken: string,
  communityId: string,
  userId: string,
) {
  return unwrap(() =>
    api.post<JoinCommunityResponseDto>(
      `${base(communityId)}/join-requests/${cid(userId)}/approve`,
      {},
      { headers: authHeaders(accessToken) },
    ),
  );
}

export async function rejectJoinRequest(
  accessToken: string,
  communityId: string,
  userId: string,
) {
  return unwrap(() =>
    api.post<JoinCommunityResponseDto>(
      `${base(communityId)}/join-requests/${cid(userId)}/reject`,
      {},
      { headers: authHeaders(accessToken) },
    ),
  );
}

export async function kickMember(
  accessToken: string,
  communityId: string,
  userId: string,
) {
  return unwrapEmpty(() =>
    api.post(`${base(communityId)}/members/${cid(userId)}/kick`, {}, {
      headers: authHeaders(accessToken),
    }),
  );
}

export async function banMember(
  accessToken: string,
  communityId: string,
  userId: string,
  body?: BanBodyDto,
) {
  return unwrap(() =>
    api.put<BanRecordDto>(`${base(communityId)}/bans/${cid(userId)}`, body ?? {}, {
      headers: authHeaders(accessToken),
    }),
  );
}

export async function unbanMember(
  accessToken: string,
  communityId: string,
  userId: string,
) {
  return unwrapEmpty(() =>
    api.delete(`${base(communityId)}/bans/${cid(userId)}`, {
      headers: authHeaders(accessToken),
    }),
  );
}

export async function listBans(
  accessToken: string,
  communityId: string,
  opts?: { limit?: number; cursor?: string },
) {
  return unwrap(() =>
    api.get<CursorListDto<BanRecordDto>>(`${base(communityId)}/bans`, {
      headers: authHeaders(accessToken),
      params: { limit: opts?.limit, cursor: opts?.cursor || undefined },
    }),
  );
}

export async function patchMember(
  accessToken: string,
  communityId: string,
  userId: string,
  body: PatchMemberBodyDto,
) {
  return unwrap(() =>
    api.patch<MemberCardDto>(
      `${base(communityId)}/members/${cid(userId)}`,
      body,
      {
        headers: authHeaders(accessToken, {
          "If-Match": `"${body.version}"`,
        }),
      },
    ),
  );
}

export async function listInvites(accessToken: string, communityId: string) {
  return unwrap(() =>
    api.get<{ items: InviteDto[] }>(`${base(communityId)}/invites`, {
      headers: authHeaders(accessToken),
    }),
  );
}

export async function createInvite(
  accessToken: string,
  communityId: string,
  body: CreateInviteBodyDto,
) {
  return unwrap(() =>
    api.post<InviteDto>(`${base(communityId)}/invites`, body, {
      headers: authHeaders(accessToken),
    }),
  );
}

export async function revokeInvite(
  accessToken: string,
  communityId: string,
  inviteId: string,
  ifMatchVersion: number,
) {
  return unwrap(() =>
    api.delete<InviteDto>(`${base(communityId)}/invites/${cid(inviteId)}`, {
      headers: authHeaders(accessToken, {
        "If-Match": `"${ifMatchVersion}"`,
      }),
    }),
  );
}

export async function previewInvite(code: string) {
  return unwrap(() =>
    api.get<InvitePreviewDto>(`/community/v1/invites/${cid(code)}`),
  );
}

export async function redeemInvite(
  accessToken: string,
  code: string,
  idempotencyKey: string,
) {
  return unwrap(() =>
    api.post<RedeemInviteResponseDto>(
      `/community/v1/invites/${cid(code)}/redeem`,
      {},
      {
        headers: authHeaders(accessToken, {
          "Idempotency-Key": idempotencyKey,
        }),
      },
    ),
  );
}

export async function listRedemptions(
  accessToken: string,
  communityId: string,
  inviteId: string,
  opts?: { limit?: number; cursor?: string },
) {
  return unwrap(() =>
    api.get<CursorListDto<InviteRedemptionItemDto>>(
      `${base(communityId)}/invites/${cid(inviteId)}/redemptions`,
      {
        headers: authHeaders(accessToken),
        params: {
          limit: opts?.limit,
          cursor: opts?.cursor || undefined,
        },
      },
    ),
  );
}

export async function createOwnershipTransfer(
  accessToken: string,
  communityId: string,
  body: CreateOwnershipTransferBodyDto,
  idempotencyKey: string,
) {
  return unwrap(() =>
    api.post<OwnershipTransferDto>(
      `${base(communityId)}/ownership-transfers`,
      body,
      {
        headers: authHeaders(accessToken, {
          "Idempotency-Key": idempotencyKey,
        }),
      },
    ),
  );
}

export async function getPendingOwnershipTransfer(
  accessToken: string,
  communityId: string,
) {
  try {
    return await unwrap(() =>
      api.get<OwnershipTransferDto>(
        `${base(communityId)}/ownership-transfers/pending`,
        { headers: authHeaders(accessToken) },
      ),
    );
  } catch (err) {
    if (err instanceof IdentityApiError && err.status === 404) return null;
    throw err;
  }
}

export async function acceptOwnershipTransfer(
  accessToken: string,
  transferId: string,
) {
  return unwrap(() =>
    api.post<OwnershipTransferDto>(
      `/community/v1/ownership-transfers/${cid(transferId)}/accept`,
      {},
      { headers: authHeaders(accessToken) },
    ),
  );
}

export async function cancelOwnershipTransfer(
  accessToken: string,
  transferId: string,
) {
  return unwrap(() =>
    api.post<OwnershipTransferDto>(
      `/community/v1/ownership-transfers/${cid(transferId)}/cancel`,
      {},
      { headers: authHeaders(accessToken) },
    ),
  );
}

export async function listAuditLog(
  accessToken: string,
  communityId: string,
  opts?: { limit?: number; cursor?: string; resourceType?: string },
) {
  return unwrap(() =>
    api.get<CursorListDto<AuditLogItemDto>>(`${base(communityId)}/audit-log`, {
      headers: authHeaders(accessToken),
      params: {
        limit: opts?.limit,
        cursor: opts?.cursor || undefined,
        resource_type: opts?.resourceType || undefined,
      },
    }),
  );
}

export const liveCommunityClient: CommunityClient = {
  getHeader: getCommunityHeader,
  getCommunityPreview,
  getMyPermissions,
  listChannels,
  listMembers,
  getMember,
  listMyCommunities,
  discover: discoverCommunities,
  listRoles,
  listRoleMembers,
  checkSlug,
  createCommunity,
  joinCommunity,
  leaveCommunity,
  patchCommunity,
  archiveCommunity,
  restoreCommunity,
  deleteCommunity,
  requestUploadUrl,
  createCategory,
  patchCategory,
  archiveCategory,
  createChannel,
  getChannel,
  patchChannel,
  moveChannel,
  archiveChannel,
  restoreChannel,
  deleteChannel,
  listOverrides,
  putOverride,
  deleteOverride,
  createRole,
  patchRole,
  deleteRole,
  reorderRoles,
  grantRole,
  revokeRole,
  listJoinRequests,
  approveJoinRequest,
  rejectJoinRequest,
  kickMember,
  banMember,
  unbanMember,
  listBans,
  patchMember,
  listInvites,
  createInvite,
  revokeInvite,
  previewInvite,
  redeemInvite,
  listRedemptions,
  createOwnershipTransfer,
  getPendingOwnershipTransfer,
  acceptOwnershipTransfer,
  cancelOwnershipTransfer,
  listAuditLog,
};

export { IdentityApiError };
