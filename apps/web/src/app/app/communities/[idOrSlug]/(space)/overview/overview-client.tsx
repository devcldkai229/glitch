"use client";

import { useCommunityFromSlug } from "@/components/community/people/use-community-from-slug";
import { OverviewView } from "@/components/community/workspace/overview-view";

export function OverviewPageClient({ idOrSlug }: { idOrSlug: string }) {
  const community = useCommunityFromSlug(idOrSlug);
  if (!community) return null;
  return <OverviewView community={community} />;
}
