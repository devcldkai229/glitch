import type { CommunityWorld } from "@/data/community/types";
import type { DiscoverCommunityItemDto } from "@/lib/api/community-types";

/** Map discover wire row → minimal CommunityWorld for existing discover UI cards. */
export function discoverItemToWorld(row: DiscoverCommunityItemDto): CommunityWorld {
  return {
    id: row.id,
    slug: row.slug,
    name: row.name,
    description: "",
    lettermark: row.name.slice(0, 1).toUpperCase() || "?",
    accent: "workshop",
    visibility: "PUBLIC",
    joinPolicy: "OPEN",
    memberCount: row.member_count,
    memberLimit: null,
    topicKeys: [],
    topicCategory: "technology",
    coverImage: "/topics/tech.programming.webp",
    rules: [],
    publicChannels: [],
  };
}
