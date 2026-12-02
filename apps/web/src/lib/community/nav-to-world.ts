import type { CommunityWorld } from "@/data/community/types";
import { communityTheme } from "@/lib/community/community-theme";
import type { WorkspaceHydrateNav } from "@/lib/community/workspace-hydrate";

/** Minimal CommunityWorld (the view model community components take) from the hydrate nav. */
export function navToCommunityWorld(nav: WorkspaceHydrateNav): CommunityWorld {
  const theme = communityTheme(nav.topicKeys, nav.name);
  return {
    id: nav.id,
    slug: nav.slug,
    name: nav.name,
    description: nav.description,
    lettermark: nav.lettermark,
    accent: theme.accent,
    visibility: nav.visibility,
    joinPolicy: nav.joinPolicy,
    memberCount: nav.memberCount,
    memberLimit: nav.memberLimit,
    topicKeys: theme.topicKeys,
    topicCategory: theme.category,
    coverImage: "",
    artwork: theme.artwork,
    rules: [],
    publicChannels: [],
  };
}
