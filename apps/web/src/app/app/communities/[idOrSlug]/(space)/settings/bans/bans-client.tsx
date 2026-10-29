"use client";

import { BanList } from "@/components/community/people/ban-list";
import { useCommunityFromSlug } from "@/components/community/people/use-community-from-slug";

export function BansClient({ idOrSlug }: { idOrSlug: string }) {
  const community = useCommunityFromSlug(idOrSlug);
  if (!community) return null;
  return <BanList community={community} />;
}
