"use client";

import { use } from "react";

import { UsagePanel } from "@/components/subscription/usage-panel";
import { CommunityBillingFrame } from "../billing-frame";

export default function CommunityMembershipUsagePage({ params }: { params: Promise<{ idOrSlug: string }> }) {
  const { idOrSlug } = use(params);
  return (
    <CommunityBillingFrame idOrSlug={idOrSlug}>
      {(community) => <UsagePanel scope={{ type: "COMMUNITY", id: community.id }} />}
    </CommunityBillingFrame>
  );
}
