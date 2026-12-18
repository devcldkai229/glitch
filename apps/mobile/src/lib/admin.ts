/**
 * Creating and running a community from the phone, through the same
 * Community routes as the web (lib/api/community.ts) behind /api/gw.
 * Community is the authority: the phone only hides controls the caller's
 * permission bits do not allow, and every call is checked again there.
 */
import type {
  BanRecordDto,
  CategoryDto,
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
} from "@glitch/client/api/community-types";
import { permissionBitSetFromBitString } from "@glitch/client/community/bitstring";
import type { PermissionBit } from "@glitch/client/community/types";
import { useQuery } from "@tanstack/react-query";
import * as Crypto from "expo-crypto";
import { api } from "./api";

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
};

export const admin = {
  slugAvailable: (slug: string) => api<{ available: boolean; normalized: string }>("GET", `${C}/communities/slug-availability`, { query: { slug } }),
  create: (body: CreateCommunityBodyDto) =>
    api<CreateCommunityResponseDto>("POST", `${C}/communities`, { body, headers: { "Idempotency-Key": Crypto.randomUUID() } }),
  header: (id: string) => api<CommunityHeaderDto>("GET", base(id)),
  patch: (id: string, body: PatchCommunityBodyDto) => api<CommunityHeaderDto>("PATCH", base(id), { body, ifMatch: body.version }),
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

  invites: (id: string) => api<{ items: InviteDto[] }>("GET", `${base(id)}/invites`),
  createInvite: (id: string, body: CreateInviteBodyDto) => api<InviteDto>("POST", `${base(id)}/invites`, { body }),
  revokeInvite: (id: string, invite: InviteDto) => api<InviteDto>("DELETE", `${base(id)}/invites/${enc(invite.id)}`, { ifMatch: invite.version }),
};

/** The caller's community-wide permission bits (UI hints only). */
export function usePermissions(communityId: string) {
  const q = useQuery({
    queryKey: adminKeys.perms(communityId),
    staleTime: 30_000,
    queryFn: () => admin.myPermissions(communityId),
  });
  const bits = q.data ? safeBits(q.data.permissions) : new Set<PermissionBit>();
  return { ...q, can: (b: PermissionBit) => bits.has("ADMINISTRATOR") || bits.has(b) };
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
