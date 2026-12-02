"use client";

import { useCommunityFromSlug } from "@/components/community/people/use-community-from-slug";
import { CommunityGlints } from "@/components/glints/community-glints";

export function GlintsPageClient({ idOrSlug }: { idOrSlug: string }) {
  const community = useCommunityFromSlug(idOrSlug);
  if (!community) return null;
  return (
    <div className="min-h-0 flex-1 overflow-y-auto">
      <CommunityGlints community={community} />
    </div>
  );
}
