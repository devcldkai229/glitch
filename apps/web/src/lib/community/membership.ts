/** Join call-to-action rules for the community page (the server decides the real outcome). */

import type {
  CommunityWorld,
  MembershipStatus,
} from "../../data/community/types";

export function canShowPublicChannels(
  community: CommunityWorld,
  membership: MembershipStatus,
): boolean {
  if (community.visibility === "PRIVATE" && membership !== "ACTIVE") {
    return false;
  }
  return community.publicChannels.length > 0;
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
