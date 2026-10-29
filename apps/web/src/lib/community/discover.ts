import type { TopicCategory } from "../../data/onboarding/topics";
import type { CommunityWorld } from "../../data/community/types";

export function filterCommunities(
  worlds: CommunityWorld[],
  opts: {
    query: string;
    category: TopicCategory | "all";
    topicKey: string | null;
  },
): CommunityWorld[] {
  const q = opts.query.trim().toLowerCase();
  return worlds.filter((c) => {
    if (opts.category !== "all" && c.topicCategory !== opts.category) {
      return false;
    }
    if (opts.topicKey && !c.topicKeys.includes(opts.topicKey)) {
      return false;
    }
    if (!q) return true;
    const hay = `${c.name} ${c.description} ${c.slug} ${c.topicKeys.join(" ")}`.toLowerCase();
    return hay.includes(q);
  });
}

export function featuredCommunities(worlds: CommunityWorld[]): CommunityWorld[] {
  const featured = worlds.filter((c) => c.featured);
  return featured.length > 0 ? featured : worlds.slice(0, 2);
}
