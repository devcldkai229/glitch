"use client";

import {
  newIdempotencyKey,
  useCommunityAccessToken,
} from "@/hooks/use-community-access-token";
import type { PermissionBit } from "@/data/community/types";
import { isCommunityLive } from "@/lib/community/community-data-source";
import { hasEffectiveCapability } from "@/lib/community/permissions";
import { useCommunityWorkspaceStore } from "@/stores/community-workspace-store";

/**
 * Live vs fixture gate for Community admin/people surfaces.
 * Prefer #15 livePermissionBits over persona when live.
 */
export function useLiveCommunityGate() {
  const live = isCommunityLive();
  const { accessToken, status: authStatus } = useCommunityAccessToken();
  const persona = useCommunityWorkspaceStore((s) => s.persona);
  const liveBits = useCommunityWorkspaceStore((s) => s.livePermissionBits);

  function can(bit: PermissionBit): boolean {
    return hasEffectiveCapability(persona, live ? liveBits : null, bit);
  }

  return {
    live,
    accessToken,
    authStatus,
    persona,
    liveBits: live ? liveBits : null,
    can,
    newIdempotencyKey,
  };
}
