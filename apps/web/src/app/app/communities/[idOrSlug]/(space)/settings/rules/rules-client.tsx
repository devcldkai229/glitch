"use client";

import { CommunityRulesEditor } from "@/components/community/admin/community-rules-editor";
import { useCommunityFromSlug } from "@/components/community/people/use-community-from-slug";

export function RulesClient({ idOrSlug }: { idOrSlug: string }) {
  const community = useCommunityFromSlug(idOrSlug);
  if (!community) return null;
  return <CommunityRulesEditor community={community} />;
}
