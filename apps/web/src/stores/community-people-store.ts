"use client";

/**
 * CE03 people / roles / bans / overrides / join-requests.
 * Lost on refresh. Not Community Service authority.
 */

import { create } from "zustand";

import {
  emptyPeopleBundle,
  initialPeopleBundle,
  PEOPLE_BUNDLES,
} from "@/data/community/people-fixtures";
import type {
  ChannelOverride,
  CommunityPeopleBundle,
  CommunityRole,
  OverrideState,
  PermissionBit,
} from "@/data/community/types";
import {
  approveJoinRequestMember,
  applyBan,
  applyKick,
  applyTimeout,
  applyUnban,
} from "@/lib/community/moderation";
import { applyOverrideBit } from "@/lib/community/effective-permissions";
import { isCommunityLive } from "@/lib/community/community-data-source";
import { canEditRole, canGrantBit } from "@/lib/community/permissions";
import { useCommunityPreviewStore } from "@/stores/community-preview-store";

function cloneBundles(): Record<string, CommunityPeopleBundle> {
  if (isCommunityLive()) return {};
  const map: Record<string, CommunityPeopleBundle> = {};
  for (const b of PEOPLE_BUNDLES) {
    const copy = initialPeopleBundle(b.communityId);
    if (copy) map[b.communityId] = copy;
  }
  return map;
}

function bumpMemberCount(communityId: string, delta: number) {
  useCommunityPreviewStore.setState((s) => ({
    worlds: s.worlds.map((w) =>
      w.id === communityId
        ? { ...w, memberCount: Math.max(0, w.memberCount + delta) }
        : w,
    ),
  }));
}

type PeopleState = {
  bundles: Record<string, CommunityPeopleBundle>;
  lastNotice: string | null;
  ensureBundle: (communityId: string) => CommunityPeopleBundle;
  getBundle: (communityId: string) => CommunityPeopleBundle | undefined;
  // roles
  createRole: (
    communityId: string,
    opts: {
      name: string;
      color: string;
      actorTopPriority: number;
      actorBits: PermissionBit[];
    },
  ) => { ok: boolean; message: string };
  updateRoleBits: (
    communityId: string,
    roleId: string,
    allowBits: PermissionBit[],
    actorTopPriority: number,
    actorBits: PermissionBit[],
  ) => { ok: boolean; message: string };
  renameRole: (
    communityId: string,
    roleId: string,
    name: string,
    color: string,
    actorTopPriority: number,
  ) => { ok: boolean; message: string };
  deleteRole: (
    communityId: string,
    roleId: string,
    actorTopPriority: number,
  ) => { ok: boolean; message: string };
  moveRoleStep: (
    communityId: string,
    roleId: string,
    direction: "up" | "down",
    actorTopPriority: number,
  ) => { ok: boolean; message: string };
  assignRole: (
    communityId: string,
    memberId: string,
    roleId: string,
  ) => { ok: boolean; message: string };
  revokeRole: (
    communityId: string,
    memberId: string,
    roleId: string,
  ) => { ok: boolean; message: string };
  setNickname: (
    communityId: string,
    memberId: string,
    nickname: string | null,
  ) => { ok: boolean; message: string };
  // join
  approveJoin: (communityId: string, requestId: string) => { ok: boolean; message: string };
  rejectJoin: (communityId: string, requestId: string) => { ok: boolean; message: string };
  // moderation
  timeoutMember: (
    communityId: string,
    memberId: string,
    untilIso: string,
    actorIsOwner: boolean,
  ) => { ok: boolean; message: string };
  kickMember: (
    communityId: string,
    memberId: string,
    actorIsOwner: boolean,
  ) => { ok: boolean; message: string };
  banMember: (
    communityId: string,
    memberId: string,
    actorIsOwner: boolean,
    reason: string,
    expiresAt: string | null,
  ) => { ok: boolean; message: string };
  unbanUser: (
    communityId: string,
    banId: string,
  ) => { ok: boolean; message: string };
  // overrides
  setOverrideBit: (
    communityId: string,
    channelId: string,
    principalType: "ROLE" | "MEMBER",
    principalId: string,
    bit: PermissionBit,
    state: OverrideState,
  ) => { ok: boolean; message: string };
};

export const useCommunityPeopleStore = create<PeopleState>((set, get) => ({
  bundles: cloneBundles(),
  lastNotice: null,
  ensureBundle: (communityId) => {
    const existing = get().bundles[communityId];
    if (existing) return existing;
    const seeded = emptyPeopleBundle(communityId);
    set((s) => ({ bundles: { ...s.bundles, [communityId]: seeded } }));
    return seeded;
  },
  getBundle: (communityId) => get().bundles[communityId],

  createRole: (communityId, opts) => {
    const name = opts.name.trim();
    if (!name) return { ok: false, message: "Role name required." };
    const bundle = get().ensureBundle(communityId);
    if (bundle.roles.some((r) => r.name.toLowerCase() === name.toLowerCase())) {
      return { ok: false, message: "Role name already used." };
    }
    const priority = Math.max(1, Math.min(opts.actorTopPriority - 1, 10));
    const role: CommunityRole = {
      id: `role-demo-${Math.random().toString(36).slice(2, 8)}`,
      communityId,
      name,
      color: opts.color || "#94a3b8",
      priority,
      isDefault: false,
      isManaged: false,
      allowBits: [],
      denyBits: [],
      memberCountApprox: 0,
      version: 1,
    };
    set((s) => ({
      bundles: {
        ...s.bundles,
        [communityId]: { ...bundle, roles: [...bundle.roles, role] },
      },
      lastNotice: `Role “${name}” created (preview).`,
    }));
    return { ok: true, message: "Created." };
  },

  updateRoleBits: (communityId, roleId, allowBits, actorTopPriority, actorBits) => {
    const bundle = get().ensureBundle(communityId);
    const target = bundle.roles.find((r) => r.id === roleId);
    if (!target) return { ok: false, message: "Role not found." };
    const gate = canEditRole(actorTopPriority, target);
    if (!gate.ok) return { ok: false, message: gate.reason };
    for (const b of allowBits) {
      if (!canGrantBit(actorBits, b)) {
        return { ok: false, message: `Cannot grant ${b} — you do not hold it.` };
      }
    }
    set((s) => ({
      bundles: {
        ...s.bundles,
        [communityId]: {
          ...bundle,
          roles: bundle.roles.map((r) =>
            r.id === roleId
              ? { ...r, allowBits: [...allowBits], version: r.version + 1 }
              : r,
          ),
        },
      },
      lastNotice: "Role permissions updated (preview).",
    }));
    return { ok: true, message: "Updated." };
  },

  renameRole: (communityId, roleId, name, color, actorTopPriority) => {
    const bundle = get().ensureBundle(communityId);
    const target = bundle.roles.find((r) => r.id === roleId);
    if (!target) return { ok: false, message: "Role not found." };
    const gate = canEditRole(actorTopPriority, target);
    if (!gate.ok) return { ok: false, message: gate.reason };
    set((s) => ({
      bundles: {
        ...s.bundles,
        [communityId]: {
          ...bundle,
          roles: bundle.roles.map((r) =>
            r.id === roleId
              ? {
                  ...r,
                  name: name.trim() || r.name,
                  color,
                  version: r.version + 1,
                }
              : r,
          ),
        },
      },
      lastNotice: "Role renamed (preview).",
    }));
    return { ok: true, message: "Updated." };
  },

  deleteRole: (communityId, roleId, actorTopPriority) => {
    const bundle = get().ensureBundle(communityId);
    const target = bundle.roles.find((r) => r.id === roleId);
    if (!target) return { ok: false, message: "Role not found." };
    const gate = canEditRole(actorTopPriority, target);
    if (!gate.ok) return { ok: false, message: gate.reason };
    set((s) => ({
      bundles: {
        ...s.bundles,
        [communityId]: {
          ...bundle,
          roles: bundle.roles.filter((r) => r.id !== roleId),
          members: bundle.members.map((m) => ({
            ...m,
            roleIds: m.roleIds.filter((id) => id !== roleId),
          })),
          overrides: bundle.overrides.filter(
            (o) => !(o.principalType === "ROLE" && o.principalId === roleId),
          ),
        },
      },
      lastNotice: "Role deleted; grants and overrides cleared (preview).",
    }));
    return { ok: true, message: "Deleted." };
  },

  moveRoleStep: (communityId, roleId, direction, actorTopPriority) => {
    const bundle = get().ensureBundle(communityId);
    const target = bundle.roles.find((r) => r.id === roleId);
    if (!target) return { ok: false, message: "Role not found." };
    if (target.isDefault) {
      return { ok: false, message: "Cannot reorder @everyone." };
    }
    const gate = canEditRole(actorTopPriority, target);
    if (!gate.ok) return { ok: false, message: gate.reason };
    const sortable = [...bundle.roles]
      .filter((r) => !r.isDefault)
      .sort((a, b) => a.priority - b.priority);
    const idx = sortable.findIndex((r) => r.id === roleId);
    const swap = direction === "up" ? idx + 1 : idx - 1;
    if (idx < 0 || swap < 0 || swap >= sortable.length) {
      return { ok: false, message: "Already at edge." };
    }
    const other = sortable[swap]!;
    if (other.priority >= actorTopPriority) {
      return { ok: false, message: "Cannot move past a higher role." };
    }
    set((s) => ({
      bundles: {
        ...s.bundles,
        [communityId]: {
          ...bundle,
          roles: bundle.roles.map((r) => {
            if (r.id === target.id) {
              return { ...r, priority: other.priority, version: r.version + 1 };
            }
            if (r.id === other.id) {
              return { ...r, priority: target.priority, version: r.version + 1 };
            }
            return r;
          }),
        },
      },
      lastNotice: `Moved role ${direction}.`,
    }));
    return { ok: true, message: "Moved." };
  },

  assignRole: (communityId, memberId, roleId) => {
    const bundle = get().ensureBundle(communityId);
    set((s) => ({
      bundles: {
        ...s.bundles,
        [communityId]: {
          ...bundle,
          members: bundle.members.map((m) =>
            m.id === memberId && !m.roleIds.includes(roleId)
              ? { ...m, roleIds: [...m.roleIds, roleId] }
              : m,
          ),
        },
      },
      lastNotice: "Role assigned (preview).",
    }));
    return { ok: true, message: "Assigned." };
  },

  revokeRole: (communityId, memberId, roleId) => {
    const bundle = get().ensureBundle(communityId);
    const role = bundle.roles.find((r) => r.id === roleId);
    if (role?.isDefault) {
      return { ok: false, message: "Cannot revoke @everyone." };
    }
    set((s) => ({
      bundles: {
        ...s.bundles,
        [communityId]: {
          ...bundle,
          members: bundle.members.map((m) =>
            m.id === memberId
              ? { ...m, roleIds: m.roleIds.filter((id) => id !== roleId) }
              : m,
          ),
        },
      },
      lastNotice: "Role revoked (preview).",
    }));
    return { ok: true, message: "Revoked." };
  },

  setNickname: (communityId, memberId, nickname) => {
    const bundle = get().ensureBundle(communityId);
    set((s) => ({
      bundles: {
        ...s.bundles,
        [communityId]: {
          ...bundle,
          members: bundle.members.map((m) =>
            m.id === memberId
              ? { ...m, nickname: nickname?.trim() || null }
              : m,
          ),
        },
      },
      lastNotice: "Nickname updated (preview).",
    }));
    return { ok: true, message: "Updated." };
  },

  approveJoin: (communityId, requestId) => {
    const bundle = get().ensureBundle(communityId);
    const req = bundle.joinRequests.find((j) => j.id === requestId);
    if (!req || req.status !== "PENDING") {
      return { ok: false, message: "Request not pending." };
    }
    const everyone = bundle.roles.find((r) => r.isDefault);
    if (!everyone) return { ok: false, message: "Missing @everyone role." };
    const newMember = approveJoinRequestMember(communityId, req, everyone.id);
    set((s) => ({
      bundles: {
        ...s.bundles,
        [communityId]: {
          ...bundle,
          joinRequests: bundle.joinRequests.map((j) =>
            j.id === requestId ? { ...j, status: "APPROVED" as const } : j,
          ),
          members: [...bundle.members, newMember],
        },
      },
      lastNotice: `Approved ${req.displayName} (local membership).`,
    }));
    bumpMemberCount(communityId, 1);
    return { ok: true, message: "Approved." };
  },

  rejectJoin: (communityId, requestId) => {
    const bundle = get().ensureBundle(communityId);
    const req = bundle.joinRequests.find((j) => j.id === requestId);
    if (!req || req.status !== "PENDING") {
      return { ok: false, message: "Request not pending." };
    }
    set((s) => ({
      bundles: {
        ...s.bundles,
        [communityId]: {
          ...bundle,
          joinRequests: bundle.joinRequests.map((j) =>
            j.id === requestId ? { ...j, status: "REJECTED" as const } : j,
          ),
        },
      },
      lastNotice: `Rejected ${req.displayName} (preview only — no backend).`,
    }));
    return { ok: true, message: "Rejected." };
  },

  timeoutMember: (communityId, memberId, untilIso, actorIsOwner) => {
    const bundle = get().ensureBundle(communityId);
    const target = bundle.members.find((m) => m.id === memberId);
    if (!target) return { ok: false, message: "Member not found." };
    const out = applyTimeout(target, actorIsOwner, untilIso);
    if (!out.ok) return { ok: false, message: out.reason };
    set((s) => ({
      bundles: {
        ...s.bundles,
        [communityId]: {
          ...bundle,
          members: bundle.members.map((m) =>
            m.id === memberId ? out.member : m,
          ),
        },
      },
      lastNotice: "Member timed out (preview).",
    }));
    return { ok: true, message: "Timed out." };
  },

  kickMember: (communityId, memberId, actorIsOwner) => {
    const bundle = get().ensureBundle(communityId);
    const target = bundle.members.find((m) => m.id === memberId);
    if (!target) return { ok: false, message: "Member not found." };
    const out = applyKick(target, actorIsOwner);
    if (!out.ok) return { ok: false, message: out.reason };
    set((s) => ({
      bundles: {
        ...s.bundles,
        [communityId]: {
          ...bundle,
          members: bundle.members.map((m) =>
            m.id === memberId ? out.member : m,
          ),
        },
      },
      lastNotice: "Member kicked (preview).",
    }));
    bumpMemberCount(communityId, -1);
    return { ok: true, message: "Kicked." };
  },

  banMember: (communityId, memberId, actorIsOwner, reason, expiresAt) => {
    const bundle = get().ensureBundle(communityId);
    const target = bundle.members.find((m) => m.id === memberId);
    if (!target) return { ok: false, message: "Member not found." };
    const wasActive = target.status === "ACTIVE";
    const out = applyBan(target, actorIsOwner, bundle.bans, reason, expiresAt);
    if (!out.ok) return { ok: false, message: out.reason };
    set((s) => ({
      bundles: {
        ...s.bundles,
        [communityId]: {
          ...bundle,
          members: bundle.members.map((m) =>
            m.id === memberId ? out.member : m,
          ),
          bans: [...bundle.bans, out.ban],
        },
      },
      lastNotice: "Member banned (preview).",
    }));
    if (wasActive) bumpMemberCount(communityId, -1);
    return { ok: true, message: "Banned." };
  },

  unbanUser: (communityId, banId) => {
    const bundle = get().ensureBundle(communityId);
    const ban = bundle.bans.find((b) => b.id === banId);
    if (!ban) return { ok: false, message: "Ban not found." };
    const member = bundle.members.find((m) => m.id === ban.userId);
    const out = applyUnban(ban, member);
    if (!out.ok) return { ok: false, message: out.reason };
    set((s) => ({
      bundles: {
        ...s.bundles,
        [communityId]: {
          ...bundle,
          bans: bundle.bans.map((b) => (b.id === banId ? out.ban : b)),
          members: out.member
            ? bundle.members.map((m) =>
                m.id === out.member!.id ? out.member! : m,
              )
            : bundle.members,
        },
      },
      lastNotice: "Unbanned — user must rejoin (LEFT, not ACTIVE).",
    }));
    return { ok: true, message: "Unbanned." };
  },

  setOverrideBit: (
    communityId,
    channelId,
    principalType,
    principalId,
    bit,
    state,
  ) => {
    const bundle = get().ensureBundle(communityId);
    const existing = bundle.overrides.find(
      (o) =>
        o.channelId === channelId &&
        o.principalType === principalType &&
        o.principalId === principalId,
    );
    let overrides: ChannelOverride[];
    if (existing) {
      const bits = applyOverrideBit(existing.bits, bit, state);
      const empty = Object.keys(bits).length === 0;
      overrides = empty
        ? bundle.overrides.filter((o) => o.id !== existing.id)
        : bundle.overrides.map((o) =>
            o.id === existing.id ? { ...o, bits } : o,
          );
    } else if (state === "INHERIT") {
      return { ok: true, message: "Already inherit." };
    } else {
      overrides = [
        ...bundle.overrides,
        {
          id: `ov-${Math.random().toString(36).slice(2, 8)}`,
          communityId,
          channelId,
          principalType,
          principalId,
          bits: { [bit]: state },
        },
      ];
    }
    set((s) => ({
      bundles: {
        ...s.bundles,
        [communityId]: { ...bundle, overrides },
      },
      lastNotice: `Override ${bit} → ${state} (preview).`,
    }));
    return { ok: true, message: "Updated." };
  },
}));
