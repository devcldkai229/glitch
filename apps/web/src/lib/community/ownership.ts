/**
 * Ownership transfer rules — CE04 presentation (API plan §4.6).
 */

import type {
  MemberRecord,
  OwnershipTransfer,
  OwnershipTransferState,
} from "@/data/community/types";

export type OwnershipEligibility =
  | { ok: true }
  | {
      ok: false;
      reason:
        | "not_member"
        | "not_active"
        | "is_owner"
        | "banned"
        | "self"
        | "pending_exists";
    };

export function findPendingTransfer(
  transfers: OwnershipTransfer[],
): OwnershipTransfer | undefined {
  return transfers.find((t) => t.state === "PENDING");
}

export function canProposeTransfer(input: {
  actorIsOwner: boolean;
  recipient: MemberRecord | undefined;
  ownerUserId: string;
  transfers: OwnershipTransfer[];
  now?: Date;
}): OwnershipEligibility {
  if (!input.actorIsOwner) {
    return { ok: false, reason: "not_member" };
  }
  if (findPendingTransfer(input.transfers)) {
    return { ok: false, reason: "pending_exists" };
  }
  const r = input.recipient;
  if (!r) return { ok: false, reason: "not_member" };
  if (r.id === input.ownerUserId) return { ok: false, reason: "self" };
  if (r.isOwner) return { ok: false, reason: "is_owner" };
  if (r.status === "BANNED") return { ok: false, reason: "banned" };
  if (r.status !== "ACTIVE") return { ok: false, reason: "not_active" };
  return { ok: true };
}

export function proposeTransfer(input: {
  communityId: string;
  fromUserId: string;
  toUserId: string;
  version: number;
  now?: Date;
}): OwnershipTransfer {
  const now = input.now ?? new Date();
  const expires = new Date(now.getTime() + 7 * 24 * 60 * 60 * 1000);
  return {
    id: `xfer-${input.communityId}-${now.getTime()}`,
    communityId: input.communityId,
    fromUserId: input.fromUserId,
    toUserId: input.toUserId,
    state: "PENDING",
    createdAt: now.toISOString(),
    expiresAt: expires.toISOString(),
    version: input.version,
  };
}

export function acceptTransfer(
  transfer: OwnershipTransfer,
  actorUserId: string,
  now?: Date,
):
  | { ok: true; transfer: OwnershipTransfer }
  | { ok: false; reason: "not_recipient" | "not_pending" | "expired" } {
  if (transfer.state !== "PENDING") {
    return { ok: false, reason: "not_pending" };
  }
  if (transfer.toUserId !== actorUserId) {
    return { ok: false, reason: "not_recipient" };
  }
  const t = now ?? new Date();
  if (new Date(transfer.expiresAt).getTime() <= t.getTime()) {
    return { ok: false, reason: "expired" };
  }
  return {
    ok: true,
    transfer: { ...transfer, state: "ACCEPTED" as OwnershipTransferState },
  };
}

export function cancelTransfer(
  transfer: OwnershipTransfer,
  actorUserId: string,
):
  | { ok: true; transfer: OwnershipTransfer }
  | { ok: false; reason: "not_initiator" | "not_pending" } {
  if (transfer.state !== "PENDING") {
    return { ok: false, reason: "not_pending" };
  }
  if (transfer.fromUserId !== actorUserId) {
    return { ok: false, reason: "not_initiator" };
  }
  return {
    ok: true,
    transfer: { ...transfer, state: "CANCELLED" },
  };
}

export function expireIfNeeded(
  transfer: OwnershipTransfer,
  now?: Date,
): OwnershipTransfer {
  if (transfer.state !== "PENDING") return transfer;
  const t = now ?? new Date();
  if (new Date(transfer.expiresAt).getTime() <= t.getTime()) {
    return { ...transfer, state: "EXPIRED" };
  }
  return transfer;
}
