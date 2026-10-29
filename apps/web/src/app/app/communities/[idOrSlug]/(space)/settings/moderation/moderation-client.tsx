"use client";

import { ModerationPanel } from "@/components/community/people/moderation-panel";
import { useCommunityFromSlug } from "@/components/community/people/use-community-from-slug";

export function ModerationClient({ idOrSlug }: { idOrSlug: string }) {
  const community = useCommunityFromSlug(idOrSlug);
  if (!community) return null;
  return <ModerationPanel community={community} />;
}
