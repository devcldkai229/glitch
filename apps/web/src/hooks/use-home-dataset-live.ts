"use client";

import { useMemo } from "react";
import { useQuery } from "@tanstack/react-query";

import type { CommunityPreview, HomeDataset } from "@/data/home/types";
import { useCommunityAccessToken } from "@/hooks/use-community-access-token";
import { getCommunityClient } from "@/lib/community/community-client";
import { isCommunityLive } from "@/lib/community/community-data-source";
import { myCommunityItemToView } from "@/lib/community/mappers";
import { communityQueryKeys } from "@/lib/community/query-keys";

/**
 * When Community data source is live, overlay rail/sidebar communities from #6.
 * Fixture mode returns the base dataset unchanged.
 */
export function useHomeDatasetLive(base: HomeDataset): HomeDataset {
  const live = isCommunityLive();
  const { accessToken } = useCommunityAccessToken();

  const q = useQuery({
    queryKey: [...communityQueryKeys.all, "me-communities"],
    queryFn: async () => {
      if (!accessToken) throw new Error("Sign in required");
      return getCommunityClient().listMyCommunities(accessToken);
    },
    enabled: live && Boolean(accessToken),
    staleTime: 60_000,
  });

  return useMemo(() => {
    if (!live || !q.data) return base;
    const communities: CommunityPreview[] = q.data.items.map((row) => {
      const v = myCommunityItemToView(row);
      return {
        id: v.id,
        name: v.name,
        description: "",
        category: "Joined",
        lettermark: v.name.slice(0, 1).toUpperCase() || "?",
        accent: "workshop",
        topicKeys: [],
        isJoined: true,
        memberCount: v.memberCount,
        unreadCount: 0,
        coverImage: "/topics/tech.programming.webp",
        slug: v.slug,
      };
    });
    return { ...base, communities };
  }, [live, q.data, base]);
}
