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

export type SlugAvailabilityDto = {
  available: boolean;
  normalized: string;
};

/**
 * Community reads + Phase 2a mutations.
 * Token unused by in-process fake.
 */
export type CommunityClient = {
  getHeader(accessToken: string, idOrSlug: string): Promise<CommunityHeaderDto>;
  getCommunityPreview(
    accessToken: string,
    idOrSlug: string,
  ): Promise<CommunityPreviewDto>;
  getMyPermissions(
    accessToken: string,
    communityId: string,
    channelId?: string,
  ): Promise<MyPermissionsDto>;
  listChannels(accessToken: string, communityId: string): Promise<ChannelTreeDto>;
  listMembers(
    accessToken: string,
    communityId: string,
    opts?: { limit?: number; cursor?: string },
  ): Promise<CursorListDto<MemberListItemDto>>;
  getMember(
    accessToken: string,
    communityId: string,
    userId: string,
  ): Promise<MemberCardDto>;
  listMyCommunities(accessToken: string): Promise<{ items: MyCommunityItemDto[] }>;
  discover(
    accessToken: string,
    opts?: { limit?: number; cursor?: string },
  ): Promise<CursorListDto<DiscoverCommunityItemDto>>;
  listRoles(accessToken: string, communityId: string): Promise<{ items: RoleDto[] }>;
  listRoleMembers(
    accessToken: string,
    communityId: string,
    roleId: string,
    opts?: { limit?: number; cursor?: string },
  ): Promise<CursorListDto<RoleMemberItemDto>>;

  checkSlug(accessToken: string, slug: string): Promise<SlugAvailabilityDto>;
  createCommunity(
    accessToken: string,
    body: CreateCommunityBodyDto,
    idempotencyKey?: string,
  ): Promise<CreateCommunityResponseDto>;
  joinCommunity(
    accessToken: string,
    communityId: string,
    idempotencyKey?: string,
  ): Promise<JoinCommunityResponseDto>;
  leaveCommunity(accessToken: string, communityId: string): Promise<void>;
  patchCommunity(
    accessToken: string,
    communityId: string,
    body: PatchCommunityBodyDto,
  ): Promise<CommunityHeaderDto>;
  archiveCommunity(
    accessToken: string,
    communityId: string,
    body: CommunityVersionBodyDto,
  ): Promise<CommunityHeaderDto>;
  restoreCommunity(
    accessToken: string,
    communityId: string,
    body: CommunityVersionBodyDto,
  ): Promise<CommunityHeaderDto>;
  deleteCommunity(
    accessToken: string,
    communityId: string,
    body: CommunityVersionBodyDto,
  ): Promise<void>;
  requestUploadUrl(
    accessToken: string,
    communityId: string,
    body: UploadUrlBodyDto,
  ): Promise<UploadUrlResponseDto>;

  createCategory(
    accessToken: string,
    communityId: string,
    body: CreateCategoryBodyDto,
  ): Promise<CategoryDto>;
  patchCategory(
    accessToken: string,
    communityId: string,
    categoryId: string,
    body: PatchCategoryBodyDto,
    ifMatchVersion: number,
  ): Promise<CategoryDto>;
  archiveCategory(
    accessToken: string,
    communityId: string,
    categoryId: string,
  ): Promise<void>;
  createChannel(
    accessToken: string,
    communityId: string,
    body: CreateChannelBodyDto,
  ): Promise<ChannelDetailDto>;
  getChannel(accessToken: string, channelId: string): Promise<ChannelDetailDto>;
  patchChannel(
    accessToken: string,
    channelId: string,
    body: PatchChannelBodyDto,
    ifMatchVersion: number,
  ): Promise<ChannelDetailDto>;
  moveChannel(
    accessToken: string,
    channelId: string,
    body: MoveChannelBodyDto,
    ifMatchVersion: number,
  ): Promise<ChannelDetailDto>;
  archiveChannel(
    accessToken: string,
    channelId: string,
    ifMatchVersion?: number,
  ): Promise<ChannelDetailDto | void>;
  restoreChannel(
    accessToken: string,
    channelId: string,
    ifMatchVersion: number,
  ): Promise<ChannelDetailDto>;
  deleteChannel(
    accessToken: string,
    channelId: string,
    ifMatchVersion?: number,
  ): Promise<void>;

  listOverrides(
    accessToken: string,
    channelId: string,
  ): Promise<{ items: ChannelOverrideDto[] }>;
  putOverride(
    accessToken: string,
    channelId: string,
    principalType: "ROLE" | "MEMBER",
    principalId: string,
    body: PutOverrideBodyDto,
  ): Promise<ChannelOverrideDto>;
  deleteOverride(
    accessToken: string,
    channelId: string,
    principalType: "ROLE" | "MEMBER",
    principalId: string,
  ): Promise<void>;

  createRole(
    accessToken: string,
    communityId: string,
    body: CreateRoleBodyDto,
  ): Promise<RoleDto>;
  patchRole(
    accessToken: string,
    communityId: string,
    roleId: string,
    body: PatchRoleBodyDto,
  ): Promise<RoleDto>;
  deleteRole(
    accessToken: string,
    communityId: string,
    roleId: string,
    ifMatchVersion: number,
  ): Promise<void>;
  reorderRoles(
    accessToken: string,
    communityId: string,
    body: ReorderRolesBodyDto,
  ): Promise<void>;
  grantRole(
    accessToken: string,
    communityId: string,
    userId: string,
    roleId: string,
    body?: GrantRoleBodyDto,
  ): Promise<{ created: boolean }>;
  revokeRole(
    accessToken: string,
    communityId: string,
    userId: string,
    roleId: string,
  ): Promise<void>;

  listJoinRequests(
    accessToken: string,
    communityId: string,
    opts?: { limit?: number; cursor?: string },
  ): Promise<CursorListDto<JoinRequestItemDto>>;
  approveJoinRequest(
    accessToken: string,
    communityId: string,
    userId: string,
  ): Promise<JoinCommunityResponseDto>;
  rejectJoinRequest(
    accessToken: string,
    communityId: string,
    userId: string,
  ): Promise<JoinCommunityResponseDto>;

  kickMember(
    accessToken: string,
    communityId: string,
    userId: string,
  ): Promise<void>;
  banMember(
    accessToken: string,
    communityId: string,
    userId: string,
    body?: BanBodyDto,
  ): Promise<BanRecordDto>;
  unbanMember(
    accessToken: string,
    communityId: string,
    userId: string,
  ): Promise<void>;
  listBans(
    accessToken: string,
    communityId: string,
    opts?: { limit?: number; cursor?: string },
  ): Promise<CursorListDto<BanRecordDto>>;
  patchMember(
    accessToken: string,
    communityId: string,
    userId: string,
    body: PatchMemberBodyDto,
  ): Promise<MemberCardDto>;

  listInvites(accessToken: string, communityId: string): Promise<{ items: InviteDto[] }>;
  createInvite(
    accessToken: string,
    communityId: string,
    body: CreateInviteBodyDto,
  ): Promise<InviteDto>;
  revokeInvite(
    accessToken: string,
    communityId: string,
    inviteId: string,
    ifMatchVersion: number,
  ): Promise<InviteDto>;
  previewInvite(code: string): Promise<InvitePreviewDto>;
  redeemInvite(
    accessToken: string,
    code: string,
    idempotencyKey: string,
  ): Promise<RedeemInviteResponseDto>;
  listRedemptions(
    accessToken: string,
    communityId: string,
    inviteId: string,
    opts?: { limit?: number; cursor?: string },
  ): Promise<CursorListDto<InviteRedemptionItemDto>>;

  createOwnershipTransfer(
    accessToken: string,
    communityId: string,
    body: CreateOwnershipTransferBodyDto,
    idempotencyKey: string,
  ): Promise<OwnershipTransferDto>;
  getPendingOwnershipTransfer(
    accessToken: string,
    communityId: string,
  ): Promise<OwnershipTransferDto | null>;
  acceptOwnershipTransfer(
    accessToken: string,
    transferId: string,
  ): Promise<OwnershipTransferDto>;
  cancelOwnershipTransfer(
    accessToken: string,
    transferId: string,
  ): Promise<OwnershipTransferDto>;

  listAuditLog(
    accessToken: string,
    communityId: string,
    opts?: { limit?: number; cursor?: string; resourceType?: string },
  ): Promise<CursorListDto<AuditLogItemDto>>;
};
