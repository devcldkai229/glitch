"use client";

import { JoinRequestsPanel } from "@/components/community/people/join-requests-panel";
import { useCommunityFromSlug } from "@/components/community/people/use-community-from-slug";

export function JoinRequestsClient({ idOrSlug }: { idOrSlug: string }) {
  const community = useCommunityFromSlug(idOrSlug);
  if (!community) return null;
  return <JoinRequestsPanel community={community} />;
}
