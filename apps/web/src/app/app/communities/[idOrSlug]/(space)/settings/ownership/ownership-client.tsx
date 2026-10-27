"use client";

import { OwnershipTransferPanel } from "@/components/community/admin/ownership-transfer-panel";
import { useCommunityFromSlug } from "@/components/community/people/use-community-from-slug";

export function OwnershipClient({ idOrSlug }: { idOrSlug: string }) {
  const community = useCommunityFromSlug(idOrSlug);
  if (!community) return null;
  return <OwnershipTransferPanel community={community} />;
}
