"use client";

import { useQuery } from "@tanstack/react-query";

import type { JoinRequest } from "@/data/community/types";
import { bffFetch } from "@/lib/bff/client";
import { communityQueryKeys } from "@/lib/community/query-keys";

export type JoinRequestsPage = {
  items: (JoinRequest & { avatarSeed: string | null })[];
  next_cursor: string | null;
};

/**
 * Pending join requests with names, via the BFF (Community authorizes, names
 * resolved server-side). Shared by the review page and the sidebar card, so
 * one approval updates both.
 */
export function useJoinRequests(communityId: string, slug: string, enabled: boolean) {
  return useQuery({
    queryKey: communityQueryKeys.joinRequests(communityId),
    queryFn: () =>
      bffFetch<JoinRequestsPage>(`/api/community/workspaces/${encodeURIComponent(slug)}/join-requests?limit=50`),
    enabled: enabled && Boolean(slug),
    staleTime: 30_000,
    refetchInterval: 60_000,
  });
}
