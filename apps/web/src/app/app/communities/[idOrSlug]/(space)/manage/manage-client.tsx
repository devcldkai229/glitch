"use client";

import { useCommunityFromSlug } from "@/components/community/people/use-community-from-slug";
import { LiveManageView } from "@/components/community/workspace/live-manage-view";

export function ManagePageClient({ idOrSlug }: { idOrSlug: string }) {
  const community = useCommunityFromSlug(idOrSlug);
  if (!community) return null;
  return <LiveManageView community={community} />;
}
