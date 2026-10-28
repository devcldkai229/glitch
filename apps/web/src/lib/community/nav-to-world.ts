import type { CommunityWorld } from "@/data/community/types";
import type { WorkspaceHydrateNav } from "@/lib/community/workspace-hydrate";

/** Minimal CommunityWorld for shell components that still take the fixture type. */
export function navToCommunityWorld(nav: WorkspaceHydrateNav): CommunityWorld {
  return {
    id: nav.id,
    slug: nav.slug,
    name: nav.name,
    description: nav.description,
    lettermark: nav.lettermark,
    accent: "workshop",
    visibility: nav.visibility,
    joinPolicy: nav.joinPolicy,
    memberCount: nav.memberCount,
    memberLimit: nav.memberLimit,
    topicKeys: [],
    topicCategory: "technology",
    coverImage: "",
    rules: [],
    publicChannels: [],
  };
}
