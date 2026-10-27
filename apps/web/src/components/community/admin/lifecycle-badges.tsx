"use client";

import { StatusBadge } from "@/components/community/status-badge";
import type { CommunityLifecycleState } from "@/data/community/types";
import { useCommunityAdminStore } from "@/stores/community-admin-store";

export function LifecycleBadges({ communityId }: { communityId: string }) {
  const ensure = useCommunityAdminStore((s) => s.ensureBundle);
  const bundle = useCommunityAdminStore((s) => s.bundles[communityId]);
  const meta = bundle?.meta ?? ensure(communityId).meta;
  return <LifecycleStateBadge state={meta.lifecycleState} />;
}

export function LifecycleStateBadge({
  state,
}: {
  state: CommunityLifecycleState;
}) {
  if (state === "ACTIVE") return null;
  if (state === "ARCHIVED") {
    return <StatusBadge tone="warn">ARCHIVED</StatusBadge>;
  }
  return <StatusBadge tone="danger">DELETING</StatusBadge>;
}
