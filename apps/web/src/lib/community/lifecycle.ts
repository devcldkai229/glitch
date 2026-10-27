/**
 * Community lifecycle transitions — CE04 presentation (API plan #9–#10).
 * Archive / restore / delete are owner-only.
 */

import type { CommunityLifecycleState } from "@/data/community/types";

export type LifecycleResult =
  | { ok: true; next: CommunityLifecycleState }
  | {
      ok: false;
      reason: "not_owner" | "invalid_transition" | "confirm_mismatch";
    };

export function canArchive(
  state: CommunityLifecycleState,
  isOwner: boolean,
): LifecycleResult {
  if (!isOwner) return { ok: false, reason: "not_owner" };
  if (state !== "ACTIVE") return { ok: false, reason: "invalid_transition" };
  return { ok: true, next: "ARCHIVED" };
}

export function canRestore(
  state: CommunityLifecycleState,
  isOwner: boolean,
): LifecycleResult {
  if (!isOwner) return { ok: false, reason: "not_owner" };
  if (state !== "ARCHIVED") return { ok: false, reason: "invalid_transition" };
  return { ok: true, next: "ACTIVE" };
}

export function canDelete(
  state: CommunityLifecycleState,
  isOwner: boolean,
  confirmName: string,
  communityName: string,
): LifecycleResult {
  if (!isOwner) return { ok: false, reason: "not_owner" };
  if (state === "DELETING") return { ok: false, reason: "invalid_transition" };
  if (confirmName.trim() !== communityName) {
    return { ok: false, reason: "confirm_mismatch" };
  }
  return { ok: true, next: "DELETING" };
}

export function isReadOnlyLifecycle(state: CommunityLifecycleState): boolean {
  return state === "ARCHIVED" || state === "DELETING";
}
