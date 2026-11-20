"use client";

import {
  newIdempotencyKey,
  useCommunityAccessToken,
} from "@/hooks/use-community-access-token";
import type { PermissionBit } from "@/data/community/types";
import { hasEffectiveCapability } from "@/lib/community/permissions";
import { useCommunityWorkspaceStore } from "@/stores/community-workspace-store";

/**
 * Session token and #15 permission bits for Community admin/people screens.
 * Hiding a control is never authorization — Community re-checks every call.
 */
export function useLiveCommunityGate() {
  const { accessToken, status: authStatus } = useCommunityAccessToken();
  const liveBits = useCommunityWorkspaceStore((s) => s.livePermissionBits);

  function can(bit: PermissionBit): boolean {
    return hasEffectiveCapability(liveBits, bit);
  }

  return {
    accessToken,
    authStatus,
    liveBits,
    can,
    newIdempotencyKey,
  };
}
