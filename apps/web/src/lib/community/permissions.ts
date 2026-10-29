/**
 * Local CE02/CE03 capability layer mirroring Community API Plan §6 names.
 * UI-only — Community Service remains the future authority.
 */

import type {
  ChannelNode,
  ChannelType,
  CommunityRole,
  PermissionBit,
  WorkspacePersonaKind,
} from "../../data/community/types";

/** Index order must match Go `domain/role/bits.go` §6 (bitstring codecs depend on this). */
export const ALL_PERMISSION_BITS: PermissionBit[] = [
  "VIEW_CHANNEL", // 0
  "READ_HISTORY", // 1
  "SEND_MESSAGES", // 2
  "SEND_IN_THREADS", // 3
  "CREATE_THREADS", // 4
  "ADD_REACTIONS", // 5
  "ATTACH_FILES", // 6
  "EMBED_LINKS", // 7
  "MENTION_EVERYONE", // 8
  "MANAGE_MESSAGES", // 9
  "MANAGE_THREADS", // 10
  "CREATE_INVITE", // 11
  "MANAGE_INVITES", // 12
  "CHANGE_NICKNAME", // 13
  "MANAGE_NICKNAMES", // 14
  "MODERATE_MEMBERS", // 15
  "KICK_MEMBERS", // 16
  "BAN_MEMBERS", // 17
  "MANAGE_MEMBERS", // 18
  "MANAGE_CHANNELS", // 19
  "MANAGE_ROLES", // 20
  "MANAGE_COMMUNITY", // 21
  "VIEW_AUDIT_LOG", // 22
  "START_LIVE", // 23
  "ADMINISTRATOR", // 24
];

const PERSONA_CAPS: Record<WorkspacePersonaKind, ReadonlySet<PermissionBit>> = {
  owner: new Set(ALL_PERMISSION_BITS),
  moderator: new Set([
    "VIEW_CHANNEL",
    "READ_HISTORY",
    "SEND_MESSAGES",
    "SEND_IN_THREADS",
    "CREATE_THREADS",
    "ADD_REACTIONS",
    "ATTACH_FILES",
    "EMBED_LINKS",
    "CREATE_INVITE",
    "CHANGE_NICKNAME",
    "MANAGE_MESSAGES",
    "MANAGE_THREADS",
    "MODERATE_MEMBERS",
    "KICK_MEMBERS",
    "MANAGE_NICKNAMES",
    "MANAGE_CHANNELS",
    "MANAGE_MEMBERS",
    "MENTION_EVERYONE",
  ]),
  member: new Set([
    "VIEW_CHANNEL",
    "READ_HISTORY",
    "SEND_MESSAGES",
    "SEND_IN_THREADS",
    "CREATE_THREADS",
    "ADD_REACTIONS",
    "ATTACH_FILES",
    "EMBED_LINKS",
    "CREATE_INVITE",
    "CHANGE_NICKNAME",
  ]),
  restricted: new Set(["VIEW_CHANNEL", "READ_HISTORY"]),
  visitor: new Set(["VIEW_CHANNEL", "READ_HISTORY"]),
};

export function capabilitiesFor(
  persona: WorkspacePersonaKind,
): ReadonlySet<PermissionBit> {
  return PERSONA_CAPS[persona];
}

export function hasCapability(
  persona: WorkspacePersonaKind,
  bit: PermissionBit,
): boolean {
  const caps = PERSONA_CAPS[persona];
  if (caps.has("ADMINISTRATOR")) return true;
  return caps.has(bit);
}

/** Live #15 bitstring (or fixture bits) — ADMINISTRATOR grants all. */
export function hasPermissionBit(
  bits: ReadonlySet<PermissionBit> | readonly PermissionBit[] | null | undefined,
  bit: PermissionBit,
): boolean {
  if (!bits) return false;
  const set = bits instanceof Set ? bits : new Set(bits);
  if (set.has("ADMINISTRATOR")) return true;
  return set.has(bit);
}

/**
 * Prefer live bits when present; otherwise persona demo caps.
 */
export function hasEffectiveCapability(
  persona: WorkspacePersonaKind,
  liveBits: readonly PermissionBit[] | null | undefined,
  bit: PermissionBit,
): boolean {
  if (liveBits && liveBits.length > 0) {
    return hasPermissionBit(liveBits, bit);
  }
  return hasCapability(persona, bit);
}

/** Private channels: only owner/moderator in this preview (ops-style). */
export function canViewChannel(
  persona: WorkspacePersonaKind,
  channel: ChannelNode,
): boolean {
  if (channel.state === "DELETED") return false;
  if (!hasCapability(persona, "VIEW_CHANNEL")) return false;
  if (channel.visibility === "PRIVATE") {
    return persona === "owner" || persona === "moderator";
  }
  return true;
}

export function canSendInChannel(
  persona: WorkspacePersonaKind,
  channel: ChannelNode,
): boolean {
  if (channel.state === "ARCHIVED" || channel.state === "DELETED") return false;
  if (!canViewChannel(persona, channel)) return false;
  if (channel.channelType === "ANNOUNCEMENT") {
    return canPublishAnnouncement(persona);
  }
  if (channel.channelType === "LIVE") {
    return hasCapability(persona, "START_LIVE");
  }
  return hasCapability(persona, "SEND_MESSAGES");
}

export function canPublishAnnouncement(persona: WorkspacePersonaKind): boolean {
  return (
    hasCapability(persona, "MANAGE_MESSAGES") ||
    hasCapability(persona, "ADMINISTRATOR")
  );
}

export function canManageChannels(persona: WorkspacePersonaKind): boolean {
  return hasCapability(persona, "MANAGE_CHANNELS");
}

export function canAddReactions(persona: WorkspacePersonaKind): boolean {
  return hasCapability(persona, "ADD_REACTIONS");
}

export function canAttachFiles(persona: WorkspacePersonaKind): boolean {
  return hasCapability(persona, "ATTACH_FILES");
}

export function canSendInThreads(persona: WorkspacePersonaKind): boolean {
  return hasCapability(persona, "SEND_IN_THREADS");
}

export function canCreateInvite(persona: WorkspacePersonaKind): boolean {
  return hasCapability(persona, "CREATE_INVITE");
}

export function canManageInvites(persona: WorkspacePersonaKind): boolean {
  return hasCapability(persona, "MANAGE_INVITES");
}

export function canViewAuditLog(persona: WorkspacePersonaKind): boolean {
  return hasCapability(persona, "VIEW_AUDIT_LOG");
}

export function canManageCommunity(persona: WorkspacePersonaKind): boolean {
  return hasCapability(persona, "MANAGE_COMMUNITY");
}

export function canManageRoles(persona: WorkspacePersonaKind): boolean {
  return hasCapability(persona, "MANAGE_ROLES");
}

export function canModerateMembers(persona: WorkspacePersonaKind): boolean {
  return hasCapability(persona, "MODERATE_MEMBERS");
}

export function canKickMembers(persona: WorkspacePersonaKind): boolean {
  return hasCapability(persona, "KICK_MEMBERS");
}

export function canBanMembers(persona: WorkspacePersonaKind): boolean {
  return hasCapability(persona, "BAN_MEMBERS");
}

export function canManageMembersBit(persona: WorkspacePersonaKind): boolean {
  return hasCapability(persona, "MANAGE_MEMBERS");
}

export function channelTypeLabel(type: ChannelType): string {
  switch (type) {
    case "TEXT":
      return "Text";
    case "ANNOUNCEMENT":
      return "Announcement";
    case "LIVE":
      return "Live";
  }
}

/** Actor may only edit roles with priority strictly below their top priority. */
export function canEditRole(
  actorTopPriority: number,
  target: CommunityRole,
): { ok: true } | { ok: false; reason: string } {
  if (target.isManaged || target.isDefault) {
    return { ok: false, reason: "Managed / default roles cannot be deleted or freely rewritten." };
  }
  if (target.priority >= actorTopPriority) {
    return {
      ok: false,
      reason: "You cannot edit a role at or above your highest role priority.",
    };
  }
  return { ok: true };
}

/** Actor may only grant bits they themselves hold (FR-015). */
export function canGrantBit(
  actorBits: ReadonlySet<PermissionBit> | PermissionBit[],
  bit: PermissionBit,
): boolean {
  const set = actorBits instanceof Set ? actorBits : new Set(actorBits);
  if (set.has("ADMINISTRATOR")) return true;
  return set.has(bit);
}

export function actorTopPriority(
  roles: CommunityRole[],
  roleIds: string[],
  isOwner: boolean,
): number {
  if (isOwner) return Number.MAX_SAFE_INTEGER;
  let top = 0;
  for (const id of roleIds) {
    const r = roles.find((x) => x.id === id);
    if (r && r.priority > top) top = r.priority;
  }
  return top;
}

export const WORKSPACE_PERSONAS: {
  kind: WorkspacePersonaKind;
  label: string;
  hint: string;
}[] = [
  { kind: "owner", label: "Owner", hint: "Full manage + settings" },
  { kind: "moderator", label: "Moderator", hint: "Manage channels & messages" },
  { kind: "member", label: "Member", hint: "Chat & invites" },
  { kind: "restricted", label: "Restricted", hint: "Read-only composer" },
  { kind: "visitor", label: "Visitor", hint: "Public tree only" },
];

/** Bits stripped while muted_until is in the future. */
export const MUTED_STRIP_BITS: PermissionBit[] = [
  "SEND_MESSAGES",
  "SEND_IN_THREADS",
  "ADD_REACTIONS",
  "START_LIVE",
];
