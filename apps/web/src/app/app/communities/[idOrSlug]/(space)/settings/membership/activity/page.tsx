"use client";

import { use } from "react";

import { ActivityTimeline } from "@/components/subscription/activity-timeline";
import { CommunityBillingFrame } from "../billing-frame";

export default function CommunityMembershipActivityPage({ params }: { params: Promise<{ idOrSlug: string }> }) {
  const { idOrSlug } = use(params);
  return (
    <CommunityBillingFrame idOrSlug={idOrSlug}>
      {(community) => <ActivityTimeline scope={{ type: "COMMUNITY", id: community.id }} />}
    </CommunityBillingFrame>
  );
}
