"use client";

import { use } from "react";

import { UsageStudioView } from "@/components/subscription/usage-studio-view";
import { useCommunityFromSlug } from "@/components/community/people/use-community-from-slug";

export default function CommunityMembershipUsagePage({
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
  return (
    <UsageStudioView
      subscriberType="COMMUNITY"
      subscriberId={community.id}
      backHref={`/app/communities/${community.slug}/settings/membership`}
      title={`${community.name} usage & limits`}
    />
  );
}
