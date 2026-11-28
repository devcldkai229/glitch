/**
 * Community §6 permission bitstring codecs (PostgreSQL bit(128)).
 * Bit 0 = leftmost char. Leaf module (no sibling value imports) for node:test.
 * Keep PERMISSION_BIT_ORDER in sync with ALL_PERMISSION_BITS / Go bits.go.
 */

import type { PermissionBit } from "../../data/community/types";

export const PERMISSION_BIT_WIDTH = 128;

/** Same index order as `ALL_PERMISSION_BITS` in permissions.ts / Go bits.go §6. */
export const PERMISSION_BIT_ORDER: readonly PermissionBit[] = [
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
  "PUBLISH_GLINTS",
  "MANAGE_GLINTS",
] as const;

export class BitstringError extends Error {
  constructor(message: string) {
    super(message);
    this.name = "BitstringError";
  }
}

function normalizeBitString(raw: string): string {
  const s = raw.trim();
  if (s.length > PERMISSION_BIT_WIDTH) {
    throw new BitstringError(
      `bit string length ${s.length} exceeds ${PERMISSION_BIT_WIDTH}`,
    );
  }
  for (let i = 0; i < s.length; i++) {
    const c = s[i];
    if (c !== "0" && c !== "1") {
      throw new BitstringError(`invalid bit character ${JSON.stringify(c)}`);
    }
  }
  if (s.length < PERMISSION_BIT_WIDTH) {
    return "0".repeat(PERMISSION_BIT_WIDTH - s.length) + s;
  }
  return s;
}

/** Decode wire allow_bits / deny_bits / permissions into named bits. */
export function permissionBitsFromBitString(raw: string): PermissionBit[] {
  const s = normalizeBitString(raw);
  const out: PermissionBit[] = [];
  for (let i = 0; i < PERMISSION_BIT_ORDER.length; i++) {
    if (s[i] === "1") {
      out.push(PERMISSION_BIT_ORDER[i]!);
    }
  }
  return out;
}

/** Encode named bits to a bit(128) string. */
export function bitStringFromPermissionBits(bits: readonly PermissionBit[]): string {
  const chars = Array.from({ length: PERMISSION_BIT_WIDTH }, () => "0");
  for (const bit of bits) {
    const idx = PERMISSION_BIT_ORDER.indexOf(bit);
    if (idx < 0) {
      throw new BitstringError(`unknown permission bit ${bit}`);
    }
    chars[idx] = "1";
  }
  return chars.join("");
}

export function permissionBitSetFromBitString(raw: string): Set<PermissionBit> {
  return new Set(permissionBitsFromBitString(raw));
}
