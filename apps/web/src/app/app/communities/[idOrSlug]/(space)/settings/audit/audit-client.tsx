"use client";

import { CommunityAuditTimeline } from "@/components/community/admin/community-audit-timeline";
import { useCommunityFromSlug } from "@/components/community/people/use-community-from-slug";

export function AuditClient({ idOrSlug }: { idOrSlug: string }) {
  const community = useCommunityFromSlug(idOrSlug);
  if (!community) return null;
  return <CommunityAuditTimeline community={community} />;
}
