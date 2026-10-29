"use client";

import { InviteManagement } from "@/components/community/admin/invite-management";
import { useCommunityFromSlug } from "@/components/community/people/use-community-from-slug";

export function InvitesClient({ idOrSlug }: { idOrSlug: string }) {
  const community = useCommunityFromSlug(idOrSlug);
  if (!community) return null;
  return <InviteManagement community={community} />;
}
