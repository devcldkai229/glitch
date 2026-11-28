/**
 * Community HTTP DTO shapes — match Go handlers under
 * services/community/internal/adapters/inbound/http.
 * snake_case wire only; presentation mapping lives in lib/community/mappers.ts.
 */

export type CursorListDto<T> = {
  items: T[];
  next_cursor?: string;
};

/** #1 POST /v1/communities */
export type CreateCommunityBodyDto = {
  name: string;
  slug: string;
  description?: string | null;
  visibility: string;
  join_policy: string;
  topic_keys?: string[];
};

export type CreateCommunityResponseDto = {
  id: string;
  slug: string;
  name: string;
  visibility: string;
  join_policy: string;
  member_count: number;
  version: number;
  created_at: string;
  general_id: string;
  announcements_id: string;
};

/** #3 GET header */
export type CommunityHeaderDto = {
  id: string;
  owner_user_id: string;
  slug: string;
  name: string;
  description?: string | null;
  visibility: string;
  join_policy: string;
  member_count: number;
  member_limit?: number | null;
  state: string;
  policy_version: number;
  rules?: string[];
  rules_version?: number;
  /** settings.ai: AI consent (default off) and channels opted out (GL-ADR-029). */
  ai?: CommunityAiSettingsDto;
  /** settings.topic_keys, primary first. */
  topic_keys?: string[];
  /** Main language (ISO 639-1 or "mul"), null when not set. */
  primary_language?: string | null;
  version: number;
  icon_object_key?: string | null;
  banner_object_key?: string | null;
  created_at: string;
  updated_at: string;
  /** Present on get-by-idOrSlug response */
  is_member?: boolean;
  is_owner?: boolean;
  /** Base community permission bitstring when member */
  permissions?: string;
};

/** #4 PATCH body */
export type PatchCommunityBodyDto = {
  version: number;
  name?: string | null;
  description?: string | null;
  visibility?: string | null;
  join_policy?: string | null;
  icon_object_key?: string | null;
  banner_object_key?: string | null;
  rules?: string[];
  ai?: CommunityAiSettingsDto;
  /** Replaces settings.topic_keys (catalog keys, at most 3). */
  topic_keys?: string[];
  /** Main language; "" clears it. */
  primary_language?: string;
};

export type CommunityAiSettingsDto = {
  enabled: boolean;
  disabled_channel_ids: string[];
};

/** #6 sidebar */
export type MyCommunityItemDto = {
  id: string;
  slug: string;
  name: string;
  member_count: number;
  joined_at: string;
  icon_object_key?: string | null;
  nickname?: string | null;
};

/** #7 discover */
export type DiscoverCommunityItemDto = {
  id: string;
  slug: string;
  name: string;
  member_count: number;
  created_at: string;
  icon_object_key?: string | null;
  banner_object_key?: string | null;
  description?: string | null;
  /** settings.topic_keys, primary first. */
  topic_keys?: string[];
};

/** #8 preview channel under category */
export type PreviewChannelDto = {
  id: string;
  name: string;
  slug: string;
  channel_type: string;
  visibility: string;
  position: number;
  nsfw: boolean;
  topic?: string | null;
  category_id?: string | null;
};

export type PreviewCategoryDto = {
  id?: string;
  name: string;
  position: number;
  channels: PreviewChannelDto[];
};

export type CommunityPreviewDto = {
  id: string;
  slug: string;
  name: string;
  description?: string | null;
  visibility: string;
  join_policy: string;
  member_count: number;
  state: string;
  policy_version: number;
  rules?: string[];
  rules_version?: number;
  icon_object_key?: string | null;
  banner_object_key?: string | null;
  /** settings.topic_keys, primary first. */
  topic_keys?: string[];
  categories: PreviewCategoryDto[];
};

/** #9–10 lifecycle */
export type CommunityVersionBodyDto = {
  version: number;
};

/** #11 join */
export type JoinCommunityResponseDto = {
  membership_id: string;
  status: string;
  member_count: number;
};

/** #13 / #14 members */
export type MemberListItemDto = {
  user_id: string;
  joined_at: string;
  role_ids: string[];
  nickname?: string | null;
  muted_until?: string | null;
};

export type MemberCardDto = {
  user_id: string;
  joined_at: string;
  status: string;
  version: number;
  role_ids: string[];
  nickname?: string | null;
  muted_until?: string | null;
};

export type PatchMemberBodyDto = {
  version: number;
  nickname?: string | null;
  muted_until?: string | null;
};

/** #15 my permissions — bitstring */
export type MyPermissionsDto = {
  permissions: string;
  policy_version: number;
  roles_version: number;
  channel_id?: string;
  permission_version?: number;
};

/** #18–19 join requests */
export type JoinRequestItemDto = {
  user_id: string;
  created_at: string;
};

/** #21–24 bans */
export type BanBodyDto = {
  reason?: string | null;
  duration_seconds?: number | null;
};

export type BanRecordDto = {
  id: string;
  user_id: string;
  actor_user_id: string;
  starts_at: string;
  ends_at?: string | null;
  revoked_at?: string | null;
  reason?: string | null;
  status: string;
  version: number;
};

/** #25 roles */
export type RoleDto = {
  id: string;
  name: string;
  priority: number;
  allow_bits: string;
  deny_bits: string;
  is_default: boolean;
  is_managed: boolean;
  version: number;
  color_hex?: string | null;
};

export type CreateRoleBodyDto = {
  name: string;
  priority?: number;
  allow_bits?: string;
  deny_bits?: string;
  color_hex?: string | null;
};

export type PatchRoleBodyDto = {
  version: number;
  name?: string;
  priority?: number;
  allow_bits?: string;
  deny_bits?: string;
  color_hex?: string | null;
};

export type ReorderRolesBodyDto = {
  roles: Array<{ role_id: string; priority: number; version: number }>;
};

export type GrantRoleBodyDto = {
  expires_at?: string | null;
};

export type RoleMemberItemDto = {
  user_id: string;
  membership_id: string;
  granted_at: string;
  expires_at?: string | null;
};

/** #33 channel tree */
export type ChannelTreeCategoryDto = {
  id: string;
  name: string;
  position: number;
  version: number;
};

export type ChannelTreeChannelDto = {
  id: string;
  name: string;
  slug: string;
  channel_type: string;
  visibility: string;
  position: number;
  nsfw: boolean;
  state: string;
  permission_version: number;
  category_id: string | null;
  topic?: string | null;
  /** VOICE seat cap (GL-ADR-032); absent = default 25. */
  user_limit?: number | null;
};

export type ChannelTreeDto = {
  categories: ChannelTreeCategoryDto[];
  channels: ChannelTreeChannelDto[];
};

export type CreateCategoryBodyDto = {
  name: string;
};

export type CategoryDto = {
  id: string;
  name: string;
  position: number;
  version: number;
};

export type PatchCategoryBodyDto = {
  name?: string | null;
  before_id?: string | null;
  after_id?: string | null;
};

/** #5 assets upload-url */
export type UploadUrlBodyDto = {
  asset_kind: string;
  content_type: string;
  size: number;
};

export type UploadUrlResponseDto = {
  object_key: string;
  upload_url: string;
  expires_in: number;
  max_bytes: number;
  content_type: string;
  method: string;
};

export type CreateChannelBodyDto = {
  name: string;
  slug?: string | null;
  channel_type: string;
  category_id?: string | null;
  visibility?: string | null;
  topic?: string | null;
  nsfw?: boolean;
  slowmode_seconds?: number | null;
  /** VOICE only (1..25); omitted = default 25. */
  user_limit?: number | null;
};

export type ChannelDetailDto = {
  id: string;
  community_id: string;
  name: string;
  slug: string;
  channel_type: string;
  visibility: string;
  position: number;
  nsfw: boolean;
  state: string;
  permission_version: number;
  version: number;
  category_id: string | null;
  topic?: string | null;
  slowmode_seconds?: number | null;
  retention_days?: number | null;
  user_limit?: number | null;
  permissions?: string;
};

export type PatchChannelBodyDto = {
  name?: string | null;
  slug?: string | null;
  topic?: string | null;
  nsfw?: boolean;
  visibility?: string | null;
  slowmode_seconds?: number | null;
  retention_days?: number | null;
  /** VOICE only; null clears back to the default (25). */
  user_limit?: number | null;
};

export type MoveChannelBodyDto = {
  category_id?: string | null;
  before_id?: string | null;
  after_id?: string | null;
};

/** #42–45 overrides — bitstrings */
export type ChannelOverrideDto = {
  id: string;
  channel_id: string;
  principal_type: string;
  principal_id: string;
  allow_bits: string;
  deny_bits: string;
  priority: number;
  version: number;
};

export type PutOverrideBodyDto = {
  allow_bits: string;
  deny_bits: string;
};

/** #46–51 invites */
export type CreateInviteBodyDto = {
  max_uses?: number | null;
  expires_in?: number | null;
  channel_id?: string | null;
  require_approval?: boolean;
};

export type InviteDto = {
  id: string;
  community_id: string;
  code_prefix: string;
  created_by_user_id: string;
  used_count: number;
  max_uses?: number | null;
  state: string;
  require_approval: boolean;
  created_at: string;
  updated_at: string;
  version: number;
  channel_id?: string | null;
  expires_at?: string | null;
  /** Present only on create response */
  code?: string;
};

export type InvitePreviewDto = {
  invite_id: string;
  community_id: string;
  name: string;
  slug: string;
  member_count: number;
  visibility: string;
  join_policy: string;
  require_approval: boolean;
  icon_object_key?: string | null;
  expires_at?: string | null;
  max_uses?: number | null;
  used_count?: number;
};

export type InviteRedemptionItemDto = {
  id: string;
  invite_id: string;
  redeemer_user_id: string;
  redeemed_at: string;
};

export type RedeemInviteResponseDto = {
  membership_id: string;
  status: string;
  member_count: number;
  community_id: string;
};

/** #52–55 ownership */
export type CreateOwnershipTransferBodyDto = {
  to_user_id: string;
};

export type OwnershipTransferDto = {
  id: string;
  community_id: string;
  from_user_id: string;
  to_user_id: string;
  state: string;
  expires_at: string;
  request_id: string;
  created_at: string;
  updated_at: string;
  version: number;
  accepted_at?: string | null;
};

/** #56 audit */
export type AuditLogItemDto = {
  id: string;
  community_id: string;
  resource_type: string;
  resource_id: string;
  actor_user_id: string;
  action: string;
  policy_version: number;
  created_at: string;
  reason?: string | null;
};
