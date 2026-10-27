"use client";

import { SettingsHub } from "@/components/community/people/settings-hub";
import { useCommunityFromSlug } from "@/components/community/people/use-community-from-slug";

export function SettingsClient({ idOrSlug }: { idOrSlug: string }) {
  const community = useCommunityFromSlug(idOrSlug);
  if (!community) return null;
  return <SettingsHub community={community} />;
}
