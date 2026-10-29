/**
 * Invite admin helpers — CE04 presentation (API plan §4.5).
 * Raw code is ephemeral; list only shows codePrefix.
 */

import type {
  ManagedInvite,
  ManagedInviteStatus,
} from "@/data/community/types";

const PREFIX_CHARS = "abcdefghijklmnopqrstuvwxyz0123456789";

export function randomCodePrefix(length = 4): string {
  let out = "";
  for (let i = 0; i < length; i++) {
    out += PREFIX_CHARS[Math.floor(Math.random() * PREFIX_CHARS.length)]!;
  }
  return out;
}

/** Fictional invite code — never looks like a production secret. */
export function generateRawInviteCode(prefix: string): string {
  const tail = randomCodePrefix(8);
  return `demo-${prefix}-${tail}`;
}

export type CreateInviteInput = {
  communityId: string;
  creatorId: string;
  maxUses: number | null;
  expiresAt: string | null;
  requireApproval: boolean;
  now?: Date;
};

export type CreateInviteResult = {
  invite: ManagedInvite;
  rawCode: string;
};

export function createManagedInvite(
  input: CreateInviteInput,
): CreateInviteResult {
  const now = input.now ?? new Date();
  const prefix = randomCodePrefix(4);
  const rawCode = generateRawInviteCode(prefix);
  const invite: ManagedInvite = {
    id: `inv-${input.communityId}-${now.getTime()}`,
    communityId: input.communityId,
    codePrefix: prefix,
    status: "ACTIVE",
    maxUses: input.maxUses,
    usesRemaining: input.maxUses,
    expiresAt: input.expiresAt,
    requireApproval: input.requireApproval,
    createdAt: now.toISOString(),
    creatorId: input.creatorId,
  };
  return { invite, rawCode };
}

export function revokeInvite(invite: ManagedInvite): ManagedInvite {
  if (invite.status !== "ACTIVE") return invite;
  return { ...invite, status: "REVOKED" };
}

export function refreshInviteStatus(
  invite: ManagedInvite,
  now?: Date,
): ManagedInvite {
  if (invite.status !== "ACTIVE") return invite;
  const t = now ?? new Date();
  if (
    invite.expiresAt &&
    new Date(invite.expiresAt).getTime() <= t.getTime()
  ) {
    return { ...invite, status: "EXPIRED" as ManagedInviteStatus };
  }
  if (
    invite.usesRemaining !== null &&
    invite.usesRemaining !== undefined &&
    invite.usesRemaining <= 0
  ) {
    return { ...invite, status: "EXHAUSTED" };
  }
  return invite;
}

export function canShowRawCode(
  inviteId: string,
  revealedCodes: Record<string, string>,
): boolean {
  return Boolean(revealedCodes[inviteId]);
}
