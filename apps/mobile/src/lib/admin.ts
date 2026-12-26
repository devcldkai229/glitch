/**
 * Creating and running a community from the phone, through the same
 * Community routes as the web (lib/api/community.ts) behind /api/gw.
 * Community is the authority: the phone only hides controls the caller's
 * permission bits do not allow, and every call is checked again there.
 */
import type {
  BanRecordDto,
  CategoryDto,
  ChannelOverrideDto,
  CreateRoleBodyDto,
  OwnershipTransferDto,
  PatchRoleBodyDto,
  ChannelDetailDto,
  CommunityHeaderDto,
  CreateChannelBodyDto,
  CreateCommunityBodyDto,
  CreateCommunityResponseDto,
  CreateInviteBodyDto,
  CursorListDto,
  InviteDto,
  JoinRequestItemDto,
  MemberListItemDto,
  MyPermissionsDto,
  PatchChannelBodyDto,
  PatchCommunityBodyDto,
  RoleDto,
  UploadUrlResponseDto,
} from "@glitch/client/api/community-types";
import { bitStringFromPermissionBits, permissionBitsFromBitString, permissionBitSetFromBitString } from "@glitch/client/community/bitstring";
import type { PermissionBit } from "@glitch/client/community/types";
import { useQuery } from "@tanstack/react-query";
import * as Crypto from "expo-crypto";
import { api, ApiError } from "./api";

const enc = encodeURIComponent;
const C = "/api/gw/community/v1";
const base = (id: string) => `${C}/communities/${enc(id)}`;

export const adminKeys = {
  header: (id: string) => ["community", "header", id] as const,
  perms: (id: string) => ["community", "perms", id] as const,
  members: (id: string) => ["community", "members", id] as const,
  roles: (id: string) => ["community", "roles", id] as const,
  bans: (id: string) => ["community", "bans", id] as const,
  requests: (id: string) => ["community", "requests", id] as const,
  invites: (id: string) => ["community", "invites", id] as const,
  overrides: (channelId: string) => ["community", "overrides", channelId] as const,
  transfer: (id: string) => ["community", "transfer", id] as const,
};

export const admin = {
  slugAvailable: (slug: string) => api<{ available: boolean; normalized: string }>("GET", `${C}/communities/slug-availability`, { query: { slug } }),
  create: (body: CreateCommunityBodyDto) =>
    api<CreateCommunityResponseDto>("POST", `${C}/communities`, { body, headers: { "Idempotency-Key": Crypto.randomUUID() } }),
  header: (id: string) => api<CommunityHeaderDto>("GET", base(id)),
  patch: (id: string, body: PatchCommunityBodyDto) => api<CommunityHeaderDto>("PATCH", base(id), { body, ifMatch: body.version }),
  uploadUrl: (id: string, kind: "icon" | "banner", contentType: string, size: number) =>
    api<UploadUrlResponseDto>("POST", `${base(id)}/assets/upload-url`, { body: { asset_kind: kind, content_type: contentType, size } }),
  myPermissions: (id: string) => api<MyPermissionsDto>("GET", `${base(id)}/me/permissions`),

  createCategory: (id: string, name: string) => api<CategoryDto>("POST", `${base(id)}/categories`, { body: { name } }),
  createChannel: (id: string, body: CreateChannelBodyDto) => api<ChannelDetailDto>("POST", `${base(id)}/channels`, { body }),
  channel: (channelId: string) => api<ChannelDetailDto>("GET", `${C}/channels/${enc(channelId)}`),
  patchChannel: (channelId: string, version: number, body: PatchChannelBodyDto) =>
    api<ChannelDetailDto>("PATCH", `${C}/channels/${enc(channelId)}`, { body, ifMatch: version }),
  archiveChannel: (channelId: string, version: number) =>
    api<ChannelDetailDto>("POST", `${C}/channels/${enc(channelId)}/archive`, { body: {}, ifMatch: version }),

  members: (id: string, cursor?: string) => api<CursorListDto<MemberListItemDto>>("GET", `${base(id)}/members`, { query: { limit: 50, cursor } }),
  roles: (id: string) => api<{ items: RoleDto[] }>("GET", `${base(id)}/roles`),
  grantRole: (id: string, userId: string, roleId: string) => api<{ created: boolean }>("PUT", `${base(id)}/members/${enc(userId)}/roles/${enc(roleId)}`, { body: {} }),
  revokeRole: (id: string, userId: string, roleId: string) => api<void>("DELETE", `${base(id)}/members/${enc(userId)}/roles/${enc(roleId)}`),
  kick: (id: string, userId: string) => api<void>("POST", `${base(id)}/members/${enc(userId)}/kick`, { body: {} }),
  ban: (id: string, userId: string, reason?: string) => api<BanRecordDto>("PUT", `${base(id)}/bans/${enc(userId)}`, { body: { reason: reason || null } }),
  unban: (id: string, userId: string) => api<void>("DELETE", `${base(id)}/bans/${enc(userId)}`),
  bans: (id: string) => api<CursorListDto<BanRecordDto>>("GET", `${base(id)}/bans`, { query: { limit: 50 } }),

  requests: (id: string) => api<CursorListDto<JoinRequestItemDto>>("GET", `${base(id)}/join-requests`, { query: { limit: 50 } }),
  approve: (id: string, userId: string) => api<unknown>("POST", `${base(id)}/join-requests/${enc(userId)}/approve`, { body: {} }),
  reject: (id: string, userId: string) => api<unknown>("POST", `${base(id)}/join-requests/${enc(userId)}/reject`, { body: {} }),

  createRole: (id: string, body: CreateRoleBodyDto) => api<RoleDto>("POST", `${base(id)}/roles`, { body }),
  patchRole: (id: string, roleId: string, body: PatchRoleBodyDto) => api<RoleDto>("PATCH", `${base(id)}/roles/${enc(roleId)}`, { body, ifMatch: body.version }),
  deleteRole: (id: string, role: RoleDto) => api<void>("DELETE", `${base(id)}/roles/${enc(role.id)}`, { ifMatch: role.version }),
  reorderRoles: (id: string, roles: { role_id: string; priority: number; version: number }[]) => api<void>("PATCH", `${base(id)}/roles/order`, { body: { roles } }),

  overrides: (channelId: string) => api<{ items: ChannelOverrideDto[] }>("GET", `${C}/channels/${enc(channelId)}/permission-overrides`),
  putOverride: (channelId: string, type: "ROLE" | "MEMBER", principalId: string, body: { allow_bits: string; deny_bits: string }) =>
    api<ChannelOverrideDto>("PUT", `${C}/channels/${enc(channelId)}/permission-overrides/${type}/${enc(principalId)}`, { body }),
  deleteOverride: (channelId: string, type: "ROLE" | "MEMBER", principalId: string) =>
    api<void>("DELETE", `${C}/channels/${enc(channelId)}/permission-overrides/${type}/${enc(principalId)}`),

  /** The pending transfer, or null (404: none, 403: not the owner or the recipient). */
  pendingTransfer: (id: string) =>
    api<OwnershipTransferDto>("GET", `${base(id)}/ownership-transfers/pending`).catch((err: unknown) => {
      if (err instanceof ApiError && (err.status === 404 || err.status === 403)) return null;
      throw err;
    }),
  proposeTransfer: (id: string, toUserId: string) =>
    api<OwnershipTransferDto>("POST", `${base(id)}/ownership-transfers`, { body: { to_user_id: toUserId }, headers: { "Idempotency-Key": Crypto.randomUUID() } }),
  acceptTransfer: (transferId: string) => api<OwnershipTransferDto>("POST", `${C}/ownership-transfers/${enc(transferId)}/accept`, { body: {} }),
  cancelTransfer: (transferId: string) => api<OwnershipTransferDto>("POST", `${C}/ownership-transfers/${enc(transferId)}/cancel`, { body: {} }),

  invites: (id: string) => api<{ items: InviteDto[] }>("GET", `${base(id)}/invites`),
  createInvite: (id: string, body: CreateInviteBodyDto) => api<InviteDto>("POST", `${base(id)}/invites`, { body }),
  revokeInvite: (id: string, invite: InviteDto) => api<InviteDto>("DELETE", `${base(id)}/invites/${enc(invite.id)}`, { ifMatch: invite.version }),
};

/** Uploads a picked image and returns its object key (the caller PATCHes it in). */
export async function uploadCommunityAsset(id: string, kind: "icon" | "banner", file: { uri: string; type: string; size: number }): Promise<string> {
  const intent = await admin.uploadUrl(id, kind, file.type, file.size);
  const blob = await (await fetch(file.uri)).blob();
  const res = await fetch(intent.upload_url, { method: intent.method || "PUT", headers: { "Content-Type": intent.content_type }, body: blob });
  if (!res.ok) throw new Error("upload_failed");
  return intent.object_key;
}

/** The caller's community-wide permission bits (UI hints only). */
export function usePermissions(communityId: string) {
  const q = useQuery({
    queryKey: adminKeys.perms(communityId),
    staleTime: 30_000,
    queryFn: () => admin.myPermissions(communityId),
  });
  const bits = q.data ? safeBits(q.data.permissions) : new Set<PermissionBit>();
  return { ...q, bits, can: (b: PermissionBit) => bits.has("ADMINISTRATOR") || bits.has(b) };
}

function safeBits(raw: string): Set<PermissionBit> {
  try {
    return permissionBitSetFromBitString(raw);
  } catch {
    return new Set();
  }
}

/** Anyone who may open the admin screen (any management bit). */
export const ADMIN_BITS: PermissionBit[] = [
  "MANAGE_COMMUNITY",
  "MANAGE_CHANNELS",
  "MANAGE_ROLES",
  "MANAGE_MEMBERS",
  "KICK_MEMBERS",
  "BAN_MEMBERS",
  "MANAGE_INVITES",
  "CREATE_INVITE",
];

const ERROR_KEYS: Record<string, string> = {
  SLUG_TAKEN: "admin.errors.slugTaken",
  QUOTA_EXCEEDED: "admin.errors.quota",
  VERSION_CONFLICT: "admin.errors.conflict",
  FORBIDDEN: "admin.errors.forbidden",
  HIERARCHY_VIOLATION: "admin.errors.hierarchy",
  ALREADY_BANNED: "admin.errors.alreadyBanned",
  invalid_input: "admin.errors.invalid",
  rate_limited: "admin.errors.rateLimited",
  ROLE_NAME_TAKEN: "admin.errors.roleNameTaken",
  REAUTH_REQUIRED: "admin.errors.reauth",
  TRANSFER_PENDING: "admin.errors.transferPending",
  TRANSFER_INVALID: "admin.errors.transferInvalid",
};

/** i18n key for a Community error code (generic fallback). */
export function adminErrorKey(code: string | undefined): string {
  return (code && ERROR_KEYS[code]) || "common.error";
}

export type AdminProfile = { displayName: string; handle: string; avatarSeed?: string | null };

/** Display names for up to 50 user ids (the BFF's profile lookup). */
export function useProfiles(ids: string[]) {
  const key = [...new Set(ids.filter(Boolean))].sort().slice(0, 50).join(",");
  return useQuery({
    queryKey: ["admin", "profiles", key],
    enabled: key.length > 0,
    staleTime: 5 * 60_000,
    queryFn: () => api<{ profiles: Record<string, AdminProfile> }>("GET", "/api/bff/live/profiles", { query: { ids: key } }).then((r) => r.profiles),
  });
}

export type OverrideState = "INHERIT" | "ALLOW" | "DENY";

/** A channel override row as one state per bit (bits not listed inherit). */
export function overrideStates(row: Pick<ChannelOverrideDto, "allow_bits" | "deny_bits"> | undefined): Partial<Record<PermissionBit, OverrideState>> {
  const out: Partial<Record<PermissionBit, OverrideState>> = {};
  if (!row) return out;
  for (const b of permissionBitsFromBitString(row.allow_bits)) out[b] = "ALLOW";
  for (const b of permissionBitsFromBitString(row.deny_bits)) out[b] = "DENY";
  return out;
}

/** The PUT body for a set of states; null when every bit inherits (delete the row). */
export function overrideBody(states: Partial<Record<PermissionBit, OverrideState>>): { allow_bits: string; deny_bits: string } | null {
  const allow = (Object.keys(states) as PermissionBit[]).filter((b) => states[b] === "ALLOW");
  const deny = (Object.keys(states) as PermissionBit[]).filter((b) => states[b] === "DENY");
  if (!allow.length && !deny.length) return null;
  return { allow_bits: bitStringFromPermissionBits(allow), deny_bits: bitStringFromPermissionBits(deny) };
}

/** Role bits as a set, and back. */
export const roleBits = (raw: string) => new Set(safeBits(raw));
export const bitString = (bits: Iterable<PermissionBit>) => bitStringFromPermissionBits([...bits]);
