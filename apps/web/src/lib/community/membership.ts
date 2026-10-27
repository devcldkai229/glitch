/**
 * Local join / invite transition rules mirroring Community API Plan semantics (presentation only).
 */

import type {
  CommunityWorld,
  InvitePreview,
  MembershipStatus,
} from "../../data/community/types";

export type JoinOutcome =
  | { ok: true; next: "ACTIVE" | "PENDING"; message: string }
  | { ok: false; reason: string };

export function canShowPublicChannels(
  community: CommunityWorld,
  membership: MembershipStatus,
): boolean {
  if (community.visibility === "PRIVATE" && membership !== "ACTIVE") {
    return false;
  }
  return community.publicChannels.length > 0;
}

export function attemptJoin(
  community: CommunityWorld,
  membership: MembershipStatus,
): JoinOutcome {
  if (membership === "ACTIVE") {
    return { ok: false, reason: "You are already a member." };
  }
  if (membership === "PENDING") {
    return { ok: false, reason: "Your join request is already pending." };
  }
  if (membership === "BANNED") {
    return { ok: false, reason: "You are banned from this community." };
  }
  if (
    community.memberLimit != null &&
    community.memberCount >= community.memberLimit
  ) {
    return { ok: false, reason: "This community is full." };
  }
  switch (community.joinPolicy) {
    case "OPEN":
      return {
        ok: true,
        next: "ACTIVE",
        message: "Welcome in — you are now an active member (preview).",
      };
    case "APPROVAL":
      return {
        ok: true,
        next: "PENDING",
        message: "Request sent. Hosts will review your ask (preview).",
      };
    case "INVITE_ONLY":
      return {
        ok: false,
        reason: "This community requires an invite link.",
      };
    default:
      return { ok: false, reason: "Unable to join." };
  }
}

export function attemptInviteRedeem(
  invite: InvitePreview,
  community: CommunityWorld,
  membership: MembershipStatus,
): JoinOutcome {
  if (invite.status === "EXPIRED") {
    return { ok: false, reason: "This invite has expired." };
  }
  if (invite.status === "EXHAUSTED") {
    return { ok: false, reason: "This invite has no uses left." };
  }
  if (invite.status === "REVOKED") {
    return { ok: false, reason: "This invite was revoked." };
  }
  if (membership === "BANNED") {
    return { ok: false, reason: "You are banned from this community." };
  }
  if (membership === "ACTIVE") {
    return { ok: false, reason: "You are already a member." };
  }
  if (
    community.memberLimit != null &&
    community.memberCount >= community.memberLimit
  ) {
    return { ok: false, reason: "This community is full." };
  }
  if (invite.requireApproval || community.joinPolicy === "APPROVAL") {
    return {
      ok: true,
      next: "PENDING",
      message: "Invite accepted — awaiting approval (preview).",
    };
  }
  return {
    ok: true,
    next: "ACTIVE",
    message: "Invite redeemed — you are in (preview).",
  };
}

export type JoinCta =
  | { kind: "open"; label: string }
  | { kind: "join"; label: string }
  | { kind: "request"; label: string }
  | { kind: "invite_required"; label: string }
  | { kind: "pending"; label: string }
  | { kind: "banned"; label: string }
  | { kind: "full"; label: string };

export function joinCtaFor(
  community: CommunityWorld,
  membership: MembershipStatus,
): JoinCta {
  if (membership === "ACTIVE") {
    return { kind: "open", label: "Open community" };
  }
  if (membership === "PENDING") {
    return { kind: "pending", label: "Request pending" };
  }
  if (membership === "BANNED") {
    return { kind: "banned", label: "Banned" };
  }
  if (
    community.memberLimit != null &&
    community.memberCount >= community.memberLimit
  ) {
    return { kind: "full", label: "Community full" };
  }
  if (community.joinPolicy === "INVITE_ONLY") {
    return { kind: "invite_required", label: "Invite required" };
  }
  if (community.joinPolicy === "APPROVAL") {
    return { kind: "request", label: "Request to join" };
  }
  return { kind: "join", label: "Join community" };
}
