"use client";

import { useCommunityFromSlug } from "@/components/community/people/use-community-from-slug";
import { CommunityQaSettings } from "@/components/qa/community-qa-settings";

export function QaClient({ idOrSlug }: { idOrSlug: string }) {
  const community = useCommunityFromSlug(idOrSlug);
  if (!community) return null;
  return <CommunityQaSettings community={community} />;
}
