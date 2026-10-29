/**
 * Local moderation transition rules for CE03 (presentation only).
 */

import type { BanRecord, MemberRecord } from "../../data/community/types";

export type ModerationOutcome =
  | { ok: true; message: string }
  | { ok: false; reason: string };

export function canModerateTarget(
  actorIsOwner: boolean,
  target: MemberRecord,
): ModerationOutcome {
  if (target.isOwner) {
    return {
      ok: false,
      reason: "The community owner cannot be kicked, banned, or timed out by subordinates.",
    };
  }
  if (!actorIsOwner && target.roleIds.length === 0 && target.status !== "ACTIVE") {
    // still allow if active non-owner
  }
  return { ok: true, message: "ok" };
}

export function applyTimeout(
  target: MemberRecord,
  actorIsOwner: boolean,
  untilIso: string,
): { ok: true; member: MemberRecord } | { ok: false; reason: string } {
  const gate = canModerateTarget(actorIsOwner, target);
  if (!gate.ok) return gate;
  if (target.status !== "ACTIVE") {
    return { ok: false, reason: "Only active members can be timed out." };
  }
  return {
    ok: true,
    member: { ...target, mutedUntil: untilIso },
  };
}

export function applyKick(
  target: MemberRecord,
  actorIsOwner: boolean,
): { ok: true; member: MemberRecord } | { ok: false; reason: string } {
  const gate = canModerateTarget(actorIsOwner, target);
  if (!gate.ok) return gate;
  if (target.status !== "ACTIVE") {
    return { ok: false, reason: "Member is not active." };
  }
  return {
    ok: true,
    member: {
      ...target,
      status: "LEFT",
      roleIds: [],
      mutedUntil: null,
    },
  };
}

export function applyBan(
  target: MemberRecord,
  actorIsOwner: boolean,
  bans: BanRecord[],
  reason: string,
  expiresAt: string | null,
):
  | { ok: true; member: MemberRecord; ban: BanRecord }
  | { ok: false; reason: string } {
  const gate = canModerateTarget(actorIsOwner, target);
  if (!gate.ok) return gate;
  if (bans.some((b) => b.userId === target.id && b.status === "ACTIVE")) {
    return { ok: false, reason: "An active ban already exists for this user." };
  }
  const ban: BanRecord = {
    id: `ban-${Math.random().toString(36).slice(2, 10)}`,
    communityId: target.communityId,
    userId: target.id,
    displayName: target.displayName,
    handle: target.handle,
    status: "ACTIVE",
    reason: reason.trim() || "No reason provided",
    createdAt: new Date().toISOString(),
    expiresAt,
  };
  return {
    ok: true,
    member: {
      ...target,
      status: "BANNED",
      roleIds: [],
      mutedUntil: null,
    },
    ban,
  };
}

/** Unban does NOT auto-rejoin — membership becomes LEFT. */
export function applyUnban(
  ban: BanRecord,
  member: MemberRecord | undefined,
):
  | { ok: true; ban: BanRecord; member?: MemberRecord }
  | { ok: false; reason: string } {
  if (ban.status !== "ACTIVE") {
    return { ok: false, reason: "Ban is not active." };
  }
  const nextBan: BanRecord = { ...ban, status: "REVOKED" };
  if (!member) {
    return { ok: true, ban: nextBan };
  }
  return {
    ok: true,
    ban: nextBan,
    member: {
      ...member,
      status: "LEFT",
      roleIds: [],
      mutedUntil: null,
    },
  };
}

export function approveJoinRequestMember(
  communityId: string,
  request: {
    displayName: string;
    handle: string;
    lettermark: string;
  },
  everyoneRoleId: string,
): MemberRecord {
  return {
    id: `wm-join-${Math.random().toString(36).slice(2, 10)}`,
    communityId,
    displayName: request.displayName,
    handle: request.handle,
    nickname: null,
    lettermark: request.lettermark,
    joinedAt: new Date().toISOString(),
    status: "ACTIVE",
    roleIds: [everyoneRoleId],
    mutedUntil: null,
    isOwner: false,
  };
}
