/**
 * UI affordances from the caller's Community permission bits (#15), named as
 * in Community API Plan §6. Hiding a control is never authorization: the
 * owning service re-checks every call.
 */

import type {
  ChannelNode,
  ChannelType,
  CommunityRole,
  PermissionBit,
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
  "CONNECT_VOICE", // 25
  "SPEAK", // 26
  "MUTE_MEMBERS", // 27
  "DEAFEN_MEMBERS", // 28
  "MOVE_MEMBERS", // 29
  "STREAM", // 30
  "SHARE_SCREEN", // 31
  "PUBLISH_GLINTS", // 32 (GL-ADR-038)
  "MANAGE_GLINTS", // 33
];

/** Answers whether the caller holds a bit (see useMessagingCan / useLiveCommunityGate). */
export type Can = (bit: PermissionBit) => boolean;

/** Caller's #15 permission bits — ADMINISTRATOR grants all. */
export function hasPermissionBit(
  bits: ReadonlySet<PermissionBit> | readonly PermissionBit[] | null | undefined,
  bit: PermissionBit,
): boolean {
  if (!bits) return false;
  const set = bits instanceof Set ? bits : new Set(bits);
  if (set.has("ADMINISTRATOR")) return true;
  return set.has(bit);
}

/** Live bits only: no bits means no capability (fail closed). */
export function hasEffectiveCapability(
  liveBits: readonly PermissionBit[] | null | undefined,
  bit: PermissionBit,
): boolean {
  return hasPermissionBit(liveBits, bit);
}

/** The tree from Community already omits channels the caller can't see. */
export function canViewChannel(can: Can, channel: ChannelNode): boolean {
  if (channel.state === "DELETED") return false;
  return can("VIEW_CHANNEL");
}

export function canSendInChannel(can: Can, channel: ChannelNode): boolean {
  if (channel.state === "ARCHIVED" || channel.state === "DELETED") return false;
  if (!canViewChannel(can, channel)) return false;
  if (channel.channelType === "ANNOUNCEMENT") return canPublishAnnouncement(can);
  if (channel.channelType === "LIVE") return can("START_LIVE");
  return can("SEND_MESSAGES");
}

export function canPublishAnnouncement(can: Can): boolean {
  return can("MANAGE_MESSAGES") || can("ADMINISTRATOR");
}

export function channelTypeLabel(type: ChannelType): string {
  switch (type) {
    case "TEXT":
      return "Text";
    case "ANNOUNCEMENT":
      return "Announcement";
    case "LIVE":
      return "Live";
    case "VOICE":
      return "Voice";
  }
}

/**
 * Actor may only edit roles with priority strictly below their top priority.
 * @everyone is editable (permissions only; Community keeps its name and priority).
 */
export function canEditRole(
  actorTopPriority: number,
  target: CommunityRole,
): { ok: true } | { ok: false; reason: string } {
  if (target.isManaged) {
    return { ok: false, reason: "roles.managedReason" };
  }
  if (target.priority >= actorTopPriority) {
    return {
      ok: false,
      reason: "roles.priorityReason",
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

/** Bits stripped while muted_until is in the future. */
export const MUTED_STRIP_BITS: PermissionBit[] = [
  "SEND_MESSAGES",
  "SEND_IN_THREADS",
  "ADD_REACTIONS",
  "START_LIVE",
];
