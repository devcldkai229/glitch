"use client";

import { RoleManager } from "@/components/community/people/role-manager";
import { useCommunityFromSlug } from "@/components/community/people/use-community-from-slug";

export function RolesClient({ idOrSlug }: { idOrSlug: string }) {
  const community = useCommunityFromSlug(idOrSlug);
  if (!community) return null;
  return <RoleManager community={community} />;
}
