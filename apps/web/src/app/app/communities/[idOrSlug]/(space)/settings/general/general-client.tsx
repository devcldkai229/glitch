"use client";

import { GeneralSettingsForm } from "@/components/community/admin/general-settings-form";
import { useCommunityFromSlug } from "@/components/community/people/use-community-from-slug";

export function GeneralClient({ idOrSlug }: { idOrSlug: string }) {
  const community = useCommunityFromSlug(idOrSlug);
  if (!community) return null;
  return <GeneralSettingsForm community={community} />;
}
