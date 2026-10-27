/**
 * Pure client-side effective permission evaluator for CE03 previews.
 * Presentation / test-only — must not replace Community Service authz.
 */

import type {
  ChannelNode,
  ChannelOverride,
  CommunityRole,
  MemberRecord,
  OverrideState,
  PermissionBit,
} from "../../data/community/types";

/** Local copies so node:test can load this module without extensionless sibling imports. */
const ALL_PERMISSION_BITS: PermissionBit[] = [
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
  "MODERATE_MEMBERS",
  "KICK_MEMBERS",
  "BAN_MEMBERS",
  "MANAGE_MEMBERS",
  "CREATE_INVITE",
  "MANAGE_INVITES",
  "CHANGE_NICKNAME",
  "MANAGE_NICKNAMES",
  "MANAGE_CHANNELS",
  "MANAGE_ROLES",
  "MANAGE_COMMUNITY",
  "VIEW_AUDIT_LOG",
  "START_LIVE",
  "ADMINISTRATOR",
];

const MUTED_STRIP_BITS: PermissionBit[] = [
  "SEND_MESSAGES",
  "SEND_IN_THREADS",
  "ADD_REACTIONS",
  "START_LIVE",
];

export type EffectiveResult = {
  bits: Set<PermissionBit>;
  /** Why a bit is missing or present (short). */
  notes: Partial<Record<PermissionBit, string>>;
};

function unionRoleBits(
  roles: CommunityRole[],
  roleIds: string[],
): Set<PermissionBit> {
  const out = new Set<PermissionBit>();
  for (const id of roleIds) {
    const r = roles.find((x) => x.id === id);
    if (!r) continue;
    for (const b of r.allowBits) out.add(b);
  }
  return out;
}

/**
 * Base community permissions from assigned roles (+ owner admin).
 */
export function basePermissionsForMember(
  roles: CommunityRole[],
  member: MemberRecord,
  nowIso = new Date().toISOString(),
): EffectiveResult {
  const notes: EffectiveResult["notes"] = {};
  let bits = unionRoleBits(roles, member.roleIds);

  if (member.isOwner) {
    bits = new Set(ALL_PERMISSION_BITS);
    notes.ADMINISTRATOR = "Owner has full authority in this preview.";
  }

  if (member.mutedUntil && member.mutedUntil > nowIso) {
    for (const b of MUTED_STRIP_BITS) {
      if (bits.has(b)) {
        bits.delete(b);
        notes[b] = "Stripped while member is timed out.";
      }
    }
  }

  return { bits, notes };
}

/**
 * Effective channel permission: base ∪ channel overrides for roles/member.
 * DENY wins over ALLOW when both apply (deny-first preview rule).
 */
export function effectiveChannelPermissions(opts: {
  roles: CommunityRole[];
  member: MemberRecord;
  channel: ChannelNode;
  overrides: ChannelOverride[];
  nowIso?: string;
}): EffectiveResult {
  const base = basePermissionsForMember(
    opts.roles,
    opts.member,
    opts.nowIso,
  );
  const bits = new Set(base.bits);
  const notes = { ...base.notes };

  if (bits.has("ADMINISTRATOR") || opts.member.isOwner) {
    return { bits, notes };
  }

  const relevant = opts.overrides.filter(
    (o) =>
      o.channelId === opts.channel.id &&
      ((o.principalType === "MEMBER" && o.principalId === opts.member.id) ||
        (o.principalType === "ROLE" &&
          opts.member.roleIds.includes(o.principalId))),
  );

  for (const bit of ALL_PERMISSION_BITS) {
    let deny = false;
    let allow = false;
    for (const o of relevant) {
      const st = o.bits[bit];
      if (st === "DENY") deny = true;
      if (st === "ALLOW") allow = true;
    }
    if (deny) {
      bits.delete(bit);
      notes[bit] = "Denied by channel override.";
    } else if (allow) {
      bits.add(bit);
      notes[bit] = "Allowed by channel override.";
    } else {
      // inherit — keep base; annotate private channel if missing view
      if (
        bit === "VIEW_CHANNEL" &&
        opts.channel.visibility === "PRIVATE" &&
        !bits.has("VIEW_CHANNEL")
      ) {
        notes[bit] = "Private channel — no VIEW_CHANNEL from roles/overrides.";
      }
    }
  }

  if (opts.channel.state === "ARCHIVED") {
    for (const b of MUTED_STRIP_BITS) {
      bits.delete(b);
    }
    notes.SEND_MESSAGES = "Archived channels are read-only.";
  }

  return { bits, notes };
}

export function overrideStateFor(
  override: ChannelOverride | undefined,
  bit: PermissionBit,
): OverrideState {
  return override?.bits[bit] ?? "INHERIT";
}

export function applyOverrideBit(
  bits: Partial<Record<PermissionBit, OverrideState>>,
  bit: PermissionBit,
  state: OverrideState,
): Partial<Record<PermissionBit, OverrideState>> {
  const next = { ...bits };
  if (state === "INHERIT") {
    delete next[bit];
  } else {
    next[bit] = state;
  }
  return next;
}
