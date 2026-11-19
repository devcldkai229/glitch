"use client";

import { use } from "react";

import { PreviewBanner } from "@/components/subscription/preview-banner";
import { StatusTimeline } from "@/components/subscription/status-timeline";
import { useCommunityFromSlug } from "@/components/community/people/use-community-from-slug";
import { currentSubscription } from "@/lib/subscription/selectors";
import { useSubscriptionPreviewStore } from "@/stores/subscription-preview-store";

export default function CommunityMembershipActivityPage({
  params,
}: {
  params: Promise<{ idOrSlug: string }>;
}) {
  const { idOrSlug } = use(params);
  const community = useCommunityFromSlug(idOrSlug);
  const state = useSubscriptionPreviewStore();
  if (!community) {
    return (
      <p className="p-6 text-sm text-glitch-muted">Community not found.</p>
    );
  }
  const sub = currentSubscription(state, "COMMUNITY", community.id);
  const transitions = state.transitions.filter(
    (t) => sub && t.subscriptionId === sub.id,
  );

  return (
    <div className="space-y-4 p-6">
      <PreviewBanner />
      <h1 className="font-display text-xl text-glitch-text">
        {community.name} activity
      </h1>
      <StatusTimeline transitions={transitions} />
    </div>
  );
}
