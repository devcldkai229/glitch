"use client";

import { PermissionSimulator } from "@/components/community/people/permission-simulator";
import { useCommunityFromSlug } from "@/components/community/people/use-community-from-slug";

export function SimulatorClient({ idOrSlug }: { idOrSlug: string }) {
  const community = useCommunityFromSlug(idOrSlug);
  if (!community) return null;
  return <PermissionSimulator community={community} />;
}
