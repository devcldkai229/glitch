"use client";

import { CommunityAppearanceEditor } from "@/components/community/admin/community-appearance-editor";
import { useCommunityFromSlug } from "@/components/community/people/use-community-from-slug";

export function AppearanceClient({ idOrSlug }: { idOrSlug: string }) {
  const community = useCommunityFromSlug(idOrSlug);
  if (!community) return null;
  return <CommunityAppearanceEditor community={community} />;
}
