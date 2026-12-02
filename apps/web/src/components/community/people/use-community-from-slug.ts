"use client";

import { useMemo } from "react";

import { useWorkspaceHydrate } from "@/hooks/use-workspace-hydrate";
import { navToCommunityWorld } from "@/lib/community/nav-to-world";

/**
 * The community for a `(space)` route, from the workspace hydrate query that
 * the space layout already loads (same query key, so no extra request). The
 * layout renders loading and error states; this is undefined only meanwhile.
 */
export function useCommunityFromSlug(idOrSlug: string) {
  const hydrate = useWorkspaceHydrate(idOrSlug, true);
  return useMemo(
    () => (hydrate.data ? navToCommunityWorld(hydrate.data.nav) : undefined),
    [hydrate.data],
  );
}
