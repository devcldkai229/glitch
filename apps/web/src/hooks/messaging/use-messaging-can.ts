"use client";

import type { PermissionBit } from "@/data/community/types";
import { hasEffectiveCapability } from "@/lib/community/permissions";
import { isMessagingLive } from "@/lib/messaging/messaging-data-source";
import { useCommunityWorkspaceStore } from "@/stores/community-workspace-store";

/**
 * UI affordance check for messaging actions: live mode uses the caller's
 * Community permission bits (#15), fixture mode the preview persona.
 * Hiding a control is never authorization — Messaging re-checks every call.
 */
export function useMessagingCan(): (bit: PermissionBit) => boolean {
  const persona = useCommunityWorkspaceStore((s) => s.persona);
  const liveBits = useCommunityWorkspaceStore((s) => s.livePermissionBits);
  const live = isMessagingLive();
  return (bit) => hasEffectiveCapability(persona, live ? liveBits : null, bit);
}
