/**
 * Community wire DTO ↔ presentation mappers (no fetch).
 * Bitstring codecs inlined (leaf-friendly for node:test) — keep order synced with
 * bitstring.ts / permissions.ts / Go bits.go.
 */

import { communityTheme } from "./community-theme.ts";
import type {
  AuditEvent,
  BanRecord,
  CategoryNode,
  ChannelNode,
  ChannelOverride,
  ChannelType,
  ChannelVisibility,
  CommunityAdminMeta,
  CommunityLifecycleState,
  CommunityRole,
  CommunitySettingsDraft,
  CommunityVisibility,
  CreateCommunityDraft,
  CommunityWorld,
  InviteRedemption,
  JoinPolicy,
  JoinRequest,
  ManagedInvite,
  ManagedInviteStatus,
  MemberRecord,
  MemberStatus,
  OwnershipTransfer,
  OwnershipTransferState,
  OverrideState,
  PermissionBit,
  PublicChannelPreview,
} from "../../data/community/types";
import type {
  AuditLogItemDto,
  BanRecordDto,
  ChannelDetailDto,
  ChannelOverrideDto,
  ChannelTreeChannelDto,
  ChannelTreeDto,
  CommunityHeaderDto,
  CommunityPreviewDto,
  CreateCommunityBodyDto,
  CreateInviteBodyDto,
  CreateOwnershipTransferBodyDto,
  DiscoverCommunityItemDto,
  InviteDto,
  InviteRedemptionItemDto,
  JoinRequestItemDto,
  MemberCardDto,
  MemberListItemDto,
  MyCommunityItemDto,
  MyPermissionsDto,
  OwnershipTransferDto,
  PatchCommunityBodyDto,
  PatchRoleBodyDto,
  PutOverrideBodyDto,
  RoleDto,
} from "../api/community-types";

const PERMISSION_BIT_WIDTH = 128;
const PERMISSION_BIT_ORDER: readonly PermissionBit[] = [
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
];

function normalizeBitString(raw: string): string {
  const s = raw.trim();
  if (s.length > PERMISSION_BIT_WIDTH) {
    throw new Error(`bit string length ${s.length} exceeds ${PERMISSION_BIT_WIDTH}`);
  }
  for (let i = 0; i < s.length; i++) {
    const c = s[i];
    if (c !== "0" && c !== "1") {
      throw new Error(`invalid bit character ${JSON.stringify(c)}`);
    }
  }
  if (s.length < PERMISSION_BIT_WIDTH) {
    return "0".repeat(PERMISSION_BIT_WIDTH - s.length) + s;
  }
  return s;
}

function permissionBitsFromBitString(raw: string): PermissionBit[] {
  const s = normalizeBitString(raw);
  const out: PermissionBit[] = [];
  for (let i = 0; i < PERMISSION_BIT_ORDER.length; i++) {
    if (s[i] === "1") out.push(PERMISSION_BIT_ORDER[i]!);
  }
  return out;
}

function bitStringFromPermissionBits(bits: readonly PermissionBit[]): string {
  const chars = Array.from({ length: PERMISSION_BIT_WIDTH }, () => "0");
  for (const bit of bits) {
    const idx = PERMISSION_BIT_ORDER.indexOf(bit);
    if (idx < 0) throw new Error(`unknown permission bit ${bit}`);
    chars[idx] = "1";
  }
  return chars.join("");
}

/** Identity ResolveBatch overlay — Community wire never carries display names. */
export type ProfileRef = {
  displayName: string;
  handle: string;
  lettermark?: string;
  /** DiceBear seed (avatar_kind DICEBEAR); uploaded avatars fall back to the lettermark. */
  avatarSeed?: string | null;
};

export type ProfileRefMap = ReadonlyMap<string, ProfileRef> | Record<string, ProfileRef>;

function profileOf(map: ProfileRefMap | undefined, userId: string): ProfileRef {
  if (!map) return placeholderProfile(userId);
  const hit =
    map instanceof Map ? map.get(userId) : (map as Record<string, ProfileRef>)[userId];
  return hit ?? placeholderProfile(userId);
}

function placeholderProfile(userId: string): ProfileRef {
  const short = userId.replace(/-/g, "").slice(0, 6) || "user";
  return {
    displayName: "…",
    handle: short,
    lettermark: short.slice(0, 1).toUpperCase(),
  };
}

function lettermarkOf(p: ProfileRef): string {
  return p.lettermark ?? (p.displayName.slice(0, 1).toUpperCase() || "?");
}

// —— Communities ——

export function createCommunityBodyFromDraft(
  draft: CreateCommunityDraft,
): CreateCommunityBodyDto {
  return {
    name: draft.name,
    slug: draft.slug,
    description: draft.description || null,
    visibility: draft.visibility,
    join_policy: draft.joinPolicy,
    topic_keys: draft.topicKeys,
  };
}

export function communityHeaderToAdminMeta(
  h: CommunityHeaderDto,
  opts?: { rules?: string[]; coverImage?: string; iconImage?: string },
): CommunityAdminMeta {
  return {
    communityId: h.id,
    name: h.name,
    slug: h.slug,
    description: h.description ?? "",
    visibility: h.visibility as CommunityVisibility,
    joinPolicy: h.join_policy as JoinPolicy,
    rules: opts?.rules ?? h.rules ?? [],
    coverImage: opts?.coverImage ?? "",
    iconImage: opts?.iconImage,
    primaryLanguage: h.primary_language ?? "",
    ownerUserId: h.owner_user_id,
    version: h.version,
    lifecycleState: lifecycleFromState(h.state),
  };
}

function lifecycleFromState(state: string): CommunityLifecycleState {
  if (state === "ARCHIVED") return "ARCHIVED";
  if (state === "DELETING" || state === "DELETED") return "DELETING";
  return "ACTIVE";
}

/** #4 PATCH body including rules. */
export function patchCommunityBodyFromDraft(
  draft: CommunitySettingsDraft,
): PatchCommunityBodyDto {
  return {
    version: draft.baseVersion,
    name: draft.name,
    description: draft.description || null,
    visibility: draft.visibility,
    join_policy: draft.joinPolicy,
    rules: draft.rules,
    primary_language: draft.primaryLanguage,
  };
}

export type SidebarCommunityView = {
  id: string;
  slug: string;
  name: string;
  memberCount: number;
  joinedAt: string;
  iconObjectKey: string | null;
  nickname: string | null;
};

export function myCommunityItemToView(row: MyCommunityItemDto): SidebarCommunityView {
  return {
    id: row.id,
    slug: row.slug,
    name: row.name,
    memberCount: row.member_count,
    joinedAt: row.joined_at,
    iconObjectKey: row.icon_object_key ?? null,
    nickname: row.nickname ?? null,
  };
}

export type DiscoverCardView = {
  id: string;
  slug: string;
  name: string;
  memberCount: number;
  createdAt: string;
  iconObjectKey: string | null;
};

export function discoverItemToView(row: DiscoverCommunityItemDto): DiscoverCardView {
  return {
    id: row.id,
    slug: row.slug,
    name: row.name,
    memberCount: row.member_count,
    createdAt: row.created_at,
    iconObjectKey: row.icon_object_key ?? null,
  };
}

export function previewToPublicChannels(
  preview: CommunityPreviewDto,
): PublicChannelPreview[] {
  const out: PublicChannelPreview[] = [];
  for (const cat of preview.categories) {
    for (const ch of cat.channels) {
      out.push({
        id: ch.id,
        name: ch.name,
        slug: ch.slug,
        channelType: ch.channel_type as ChannelType,
        topic: ch.topic ?? undefined,
        categoryName: cat.name,
      });
    }
  }
  return out;
}

/** #8 guest/authenticated preview → CommunityWorld for detail surfaces. */
export function communityPreviewToWorld(
  preview: CommunityPreviewDto,
): CommunityWorld {
  const lettermark = preview.name
    .split(/\s+/)
    .filter(Boolean)
    .slice(0, 2)
    .map((w) => w[0]?.toUpperCase() ?? "")
    .join("") || preview.slug.slice(0, 2).toUpperCase();
  const theme = communityTheme(preview.topic_keys, preview.name);
  return {
    id: preview.id,
    slug: preview.slug,
    name: preview.name,
    description: preview.description ?? "",
    lettermark,
    accent: theme.accent,
    visibility: preview.visibility as CommunityVisibility,
    joinPolicy: preview.join_policy as JoinPolicy,
    memberCount: preview.member_count,
    memberLimit: null,
    topicKeys: theme.topicKeys,
    topicCategory: theme.category,
    coverImage: "",
    artwork: theme.artwork,
    rules: preview.rules ?? [],
    publicChannels: previewToPublicChannels(preview),
  };
}

export function inviteRedemptionDtoToView(
  row: InviteRedemptionItemDto,
  communityId: string,
  profiles?: ProfileRefMap,
): InviteRedemption {
  const p = profileOf(profiles, row.redeemer_user_id);
  return {
    id: row.id,
    inviteId: row.invite_id,
    communityId,
    redeemerDisplayName: p.displayName,
    redeemerHandle: p.handle,
    redeemedAt: row.redeemed_at,
  };
}

// —— Membership / permissions ——

export function memberListItemToView(
  row: MemberListItemDto,
  communityId: string,
  opts?: {
    profiles?: ProfileRefMap;
    ownerUserId?: string;
    status?: MemberStatus;
  },
): MemberRecord {
  const p = profileOf(opts?.profiles, row.user_id);
  return {
    id: row.user_id,
    communityId,
    displayName: p.displayName,
    handle: p.handle,
    nickname: row.nickname ?? null,
    lettermark: lettermarkOf(p),
    avatarSeed: p.avatarSeed ?? null,
    joinedAt: row.joined_at,
    status: opts?.status ?? "ACTIVE",
    roleIds: [...row.role_ids],
    mutedUntil: row.muted_until ?? null,
    isOwner: opts?.ownerUserId === row.user_id,
  };
}

export function memberCardToView(
  row: MemberCardDto,
  communityId: string,
  opts?: { profiles?: ProfileRefMap; ownerUserId?: string },
): MemberRecord {
  const p = profileOf(opts?.profiles, row.user_id);
  return {
    id: row.user_id,
    communityId,
    displayName: p.displayName,
    handle: p.handle,
    nickname: row.nickname ?? null,
    lettermark: lettermarkOf(p),
    avatarSeed: p.avatarSeed ?? null,
    joinedAt: row.joined_at,
    status: row.status as MemberStatus,
    roleIds: [...row.role_ids],
    mutedUntil: row.muted_until ?? null,
    isOwner: opts?.ownerUserId === row.user_id,
  };
}

export function joinRequestItemToView(
  row: JoinRequestItemDto,
  communityId: string,
  profiles?: ProfileRefMap,
): JoinRequest {
  const p = profileOf(profiles, row.user_id);
  return {
    id: row.user_id,
    communityId,
    displayName: p.displayName,
    handle: p.handle,
    lettermark: lettermarkOf(p),
    submittedAt: row.created_at,
    status: "PENDING",
  };
}

export function myPermissionsToBits(dto: MyPermissionsDto): PermissionBit[] {
  return permissionBitsFromBitString(dto.permissions);
}

export function myPermissionsToBitSet(dto: MyPermissionsDto): Set<PermissionBit> {
  return new Set(permissionBitsFromBitString(dto.permissions));
}

// —— Roles ——

export function roleDtoToView(row: RoleDto, communityId: string): CommunityRole {
  return {
    id: row.id,
    communityId,
    name: row.name,
    color: row.color_hex ?? "#94a3b8",
    priority: row.priority,
    isDefault: row.is_default,
    isManaged: row.is_managed,
    allowBits: permissionBitsFromBitString(row.allow_bits),
    denyBits: permissionBitsFromBitString(row.deny_bits),
    memberCountApprox: 0,
    version: row.version,
  };
}

export function roleViewToPatchBody(role: CommunityRole): PatchRoleBodyDto {
  return {
    version: role.version,
    name: role.name,
    priority: role.priority,
    allow_bits: bitStringFromPermissionBits(role.allowBits),
    deny_bits: bitStringFromPermissionBits(role.denyBits),
    color_hex: role.color || null,
  };
}

// —— Channels ——

export function channelTreeToView(
  tree: ChannelTreeDto,
  communityId: string,
): { categories: CategoryNode[]; channels: ChannelNode[] } {
  return {
    categories: tree.categories.map((c) => ({
      id: c.id,
      communityId,
      name: c.name,
      position: c.position,
      version: c.version,
    })),
    channels: tree.channels.map((ch) => treeChannelToNode(ch, communityId)),
  };
}

export function treeChannelToNode(
  ch: ChannelTreeChannelDto,
  communityId: string,
): ChannelNode {
  return {
    id: ch.id,
    communityId,
    categoryId: ch.category_id,
    name: ch.name,
    slug: ch.slug,
    channelType: ch.channel_type as ChannelType,
    visibility: ch.visibility as ChannelVisibility,
    topic: ch.topic ?? "",
    slowmodeSeconds: 0,
    nsfw: ch.nsfw,
    retentionDays: null,
    userLimit: ch.user_limit ?? null,
    state: ch.state as ChannelNode["state"],
    position: ch.position,
    unread: false,
    version: 0,
    permissionVersion: ch.permission_version,
  };
}

export function channelDetailToNode(d: ChannelDetailDto): ChannelNode {
  return {
    id: d.id,
    communityId: d.community_id,
    categoryId: d.category_id,
    name: d.name,
    slug: d.slug,
    channelType: d.channel_type as ChannelType,
    visibility: d.visibility as ChannelVisibility,
    topic: d.topic ?? "",
    slowmodeSeconds: d.slowmode_seconds ?? 0,
    nsfw: d.nsfw,
    retentionDays: d.retention_days ?? null,
    userLimit: d.user_limit ?? null,
    state: d.state as ChannelNode["state"],
    position: d.position,
    unread: false,
    version: d.version,
    permissionVersion: d.permission_version,
  };
}

// —— Overrides ——

export function overrideDtoToView(
  row: ChannelOverrideDto,
  communityId: string,
): ChannelOverride {
  const allow = new Set(permissionBitsFromBitString(row.allow_bits));
  const deny = new Set(permissionBitsFromBitString(row.deny_bits));
  const bits: Partial<Record<PermissionBit, OverrideState>> = {};
  for (const b of allow) bits[b] = "ALLOW";
  for (const b of deny) bits[b] = "DENY";
  return {
    id: row.id,
    communityId,
    channelId: row.channel_id,
    principalType: row.principal_type === "MEMBER" ? "MEMBER" : "ROLE",
    principalId: row.principal_id,
    bits,
  };
}

export function overrideBitsToPutBody(
  bits: Partial<Record<PermissionBit, OverrideState>>,
): PutOverrideBodyDto {
  const allow: PermissionBit[] = [];
  const deny: PermissionBit[] = [];
  for (const [bit, state] of Object.entries(bits) as [PermissionBit, OverrideState][]) {
    if (state === "ALLOW") allow.push(bit);
    else if (state === "DENY") deny.push(bit);
  }
  return {
    allow_bits: bitStringFromPermissionBits(allow),
    deny_bits: bitStringFromPermissionBits(deny),
  };
}

// —— Bans ——

export function banRecordToView(
  row: BanRecordDto,
  communityId: string,
  profiles?: ProfileRefMap,
): BanRecord {
  const p = profileOf(profiles, row.user_id);
  return {
    id: row.id,
    communityId,
    userId: row.user_id,
    displayName: p.displayName,
    handle: p.handle,
    status: row.status as BanRecord["status"],
    reason: row.reason ?? "",
    createdAt: row.starts_at,
    expiresAt: row.ends_at ?? null,
  };
}

// —— Invites ——

const INVITE_STATE_MAP: Record<string, ManagedInviteStatus> = {
  ACTIVE: "ACTIVE",
  REVOKED: "REVOKED",
  EXPIRED: "EXPIRED",
  EXHAUSTED: "EXHAUSTED",
};

export function inviteDtoToView(row: InviteDto): ManagedInvite {
  const max = row.max_uses ?? null;
  const used = row.used_count;
  return {
    id: row.id,
    communityId: row.community_id,
    codePrefix: row.code_prefix,
    status: INVITE_STATE_MAP[row.state] ?? "REVOKED",
    maxUses: max,
    usesRemaining: max == null ? null : Math.max(0, max - used),
    expiresAt: row.expires_at ?? null,
    requireApproval: row.require_approval,
    createdAt: row.created_at,
    creatorId: row.created_by_user_id,
  };
}

export type CreateInviteViewInput = {
  maxUses: number | null;
  expiresAt: string | null;
  channelId?: string | null;
  requireApproval: boolean;
  now?: Date;
};

export function createInviteBodyFromView(input: CreateInviteViewInput): CreateInviteBodyDto {
  const now = input.now ?? new Date();
  let expires_in: number | null = null;
  if (input.expiresAt) {
    const ms = Date.parse(input.expiresAt) - now.getTime();
    expires_in = Number.isFinite(ms) ? Math.max(0, Math.floor(ms / 1000)) : null;
  }
  return {
    max_uses: input.maxUses,
    expires_in,
    channel_id: input.channelId ?? null,
    require_approval: input.requireApproval,
  };
}

// —— Ownership / audit ——

const TRANSFER_STATE: Record<string, OwnershipTransferState> = {
  PENDING: "PENDING",
  ACCEPTED: "ACCEPTED",
  CANCELLED: "CANCELLED",
  EXPIRED: "EXPIRED",
};

export function ownershipTransferToView(row: OwnershipTransferDto): OwnershipTransfer {
  return {
    id: row.id,
    communityId: row.community_id,
    fromUserId: row.from_user_id,
    toUserId: row.to_user_id,
    state: TRANSFER_STATE[row.state] ?? "CANCELLED",
    createdAt: row.created_at,
    expiresAt: row.expires_at,
    version: row.version,
  };
}

export function createOwnershipBodyFromView(toUserId: string): CreateOwnershipTransferBodyDto {
  return { to_user_id: toUserId };
}

export function auditLogItemToView(
  row: AuditLogItemDto,
  profiles?: ProfileRefMap,
): AuditEvent {
  const p = profileOf(profiles, row.actor_user_id);
  return {
    id: row.id,
    communityId: row.community_id,
    actorId: row.actor_user_id,
    actorLabel: p.displayName !== "…" ? p.displayName : p.handle,
    action: row.action,
    resourceType: row.resource_type,
    resourceId: row.resource_id,
    summary: row.reason ?? row.action,
    createdAt: row.created_at,
  };
}
