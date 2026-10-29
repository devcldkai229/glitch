/**
 * Map workspace persona → fixture member id for CE04 ownership demos.
 */

import type {
  MemberRecord,
  WorkspacePersonaKind,
} from "@/data/community/types";

export function actorMemberForPersona(
  persona: WorkspacePersonaKind,
  members: MemberRecord[],
  ownerUserId: string,
): MemberRecord | undefined {
  if (persona === "owner") {
    return members.find((m) => m.id === ownerUserId || m.isOwner);
  }
  if (persona === "moderator") {
    return (
      members.find(
        (m) =>
          !m.isOwner &&
          m.status === "ACTIVE" &&
          m.roleIds.some((id) => id.includes("mod")),
      ) ??
      members.find((m) => !m.isOwner && m.status === "ACTIVE")
    );
  }
  if (persona === "member") {
    return members.find(
      (m) =>
        !m.isOwner &&
        m.status === "ACTIVE" &&
        !m.roleIds.some((id) => id.includes("mod")),
    );
  }
  return members.find((m) => m.status === "ACTIVE" && !m.isOwner);
}

export function actorLabelForPersona(
  persona: WorkspacePersonaKind,
  members: MemberRecord[],
  ownerUserId: string,
): string {
  const m = actorMemberForPersona(persona, members, ownerUserId);
  if (m) return m.displayName;
  return persona === "owner" ? "Owner" : persona;
}
