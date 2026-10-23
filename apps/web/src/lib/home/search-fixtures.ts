import type {
  CommunityPreview,
  ConversationPreview,
  HomeDataset,
} from "@/data/home/types";

export type HomeSearchHit =
  | { kind: "community"; item: CommunityPreview }
  | { kind: "conversation"; item: ConversationPreview };

/**
 * Client-side filter over Home fixtures only.
 * Not production search — no network, no ranking API.
 */
export function searchHomeFixtures(
  dataset: HomeDataset,
  query: string,
): HomeSearchHit[] {
  const q = query.trim().toLowerCase();
  if (!q) return [];

  const communities = [
    ...dataset.communities,
    ...dataset.discover.filter(
      (d) => !dataset.communities.some((c) => c.id === d.id),
    ),
  ];

  const communityHits: HomeSearchHit[] = communities
    .filter((c) => {
      const hay = `${c.name} ${c.description} ${c.category} ${c.topicKeys.join(" ")}`.toLowerCase();
      return hay.includes(q);
    })
    .map((item) => ({ kind: "community" as const, item }));

  const conversationHits: HomeSearchHit[] = dataset.conversations
    .filter((c) => {
      const communityName =
        communities.find((x) => x.id === c.communityId)?.name ?? "";
      const hay =
        `${communityName} #${c.channelName} ${c.authorName} ${c.messagePreview}`.toLowerCase();
      return hay.includes(q);
    })
    .map((item) => ({ kind: "conversation" as const, item }));

  return [...conversationHits, ...communityHits].slice(0, 12);
}
