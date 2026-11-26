"use client";

import { CommunityAiSettings } from "@/components/community/admin/community-ai-settings";
import { useCommunityFromSlug } from "@/components/community/people/use-community-from-slug";

export function AiClient({ idOrSlug }: { idOrSlug: string }) {
  const community = useCommunityFromSlug(idOrSlug);
  if (!community) return null;
  return <CommunityAiSettings community={community} />;
}
