import type { CommunityActivity } from "../../data/home/types";

/**
 * Deterministic local ranking for Highlights — not an ML model.
 * Higher score = more overlap with the viewer's interest topic keys.
 */
export function scoreFeedItem(
  item: CommunityActivity,
  interests: string[],
): number {
  if (interests.length === 0) return 0;
  let score = 0;
  for (const key of item.topicKeys) {
    if (interests.includes(key)) score += 2;
    else if (interests.some((i) => key === i || key.startsWith(`${i}.`))) {
      score += 1;
    }
  }
  if (item.unread) score += 1;
  return score;
}

export function filterFeedByInterests(
  items: CommunityActivity[],
  interests: string[],
  interestFilter: string | null,
): CommunityActivity[] {
  let next = items;
  if (interestFilter) {
    next = next.filter(
      (item) =>
        item.topicKeys.includes(interestFilter) ||
        item.topicKeys.some(
          (k) =>
            k === interestFilter || k.startsWith(`${interestFilter}.`),
        ),
    );
  }
  return [...next].sort((a, b) => {
    const diff = scoreFeedItem(b, interests) - scoreFeedItem(a, interests);
    if (diff !== 0) return diff;
    return Date.parse(b.createdAt) - Date.parse(a.createdAt);
  });
}
