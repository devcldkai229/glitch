"use client";

import { use } from "react";

import { CommunityPlansView } from "@/components/subscription/community-plans-view";
import { useCommunityFromSlug } from "@/components/community/people/use-community-from-slug";

export default function CommunityMembershipPlansPage({
  params,
}: {
  params: Promise<{ idOrSlug: string }>;
}) {
  const { idOrSlug } = use(params);
  const community = useCommunityFromSlug(idOrSlug);
  if (!community) {
    return (
      <p className="p-6 text-sm text-glitch-muted">Community not found.</p>
    );
  }
  return <CommunityPlansView community={community} />;
}
