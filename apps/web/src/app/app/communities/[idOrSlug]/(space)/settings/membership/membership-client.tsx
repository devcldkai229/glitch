"use client";

import { CommunityHubView } from "@/components/subscription/community-hub-view";
import { useCommunityFromSlug } from "@/components/community/people/use-community-from-slug";

export function MembershipClient({ idOrSlug }: { idOrSlug: string }) {
  const community = useCommunityFromSlug(idOrSlug);
  if (!community) {
    return (
      <p className="p-6 text-sm text-glitch-muted">Community not found.</p>
    );
  }
  return <CommunityHubView community={community} />;
}
