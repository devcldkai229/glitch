"use client";

import { CommunityLifecycleSettings } from "@/components/community/admin/community-lifecycle-settings";
import { useCommunityFromSlug } from "@/components/community/people/use-community-from-slug";

export function AdvancedClient({ idOrSlug }: { idOrSlug: string }) {
  const community = useCommunityFromSlug(idOrSlug);
  if (!community) return null;
  return <CommunityLifecycleSettings community={community} />;
}
