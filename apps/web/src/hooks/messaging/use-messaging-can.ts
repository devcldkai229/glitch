"use client";

import type { PermissionBit } from "@/data/community/types";
import { hasEffectiveCapability } from "@/lib/community/permissions";
import { useCommunityWorkspaceStore } from "@/stores/community-workspace-store";

/**
 * UI affordance check from the caller's Community permission bits (#15).
 * Hiding a control is never authorization — the services re-check every call.
 */
export function useMessagingCan(): (bit: PermissionBit) => boolean {
  const liveBits = useCommunityWorkspaceStore((s) => s.livePermissionBits);
  return (bit) => hasEffectiveCapability(liveBits, bit);
}
