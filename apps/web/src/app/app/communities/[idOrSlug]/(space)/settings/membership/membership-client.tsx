"use client";

import { LiveBillingView } from "@/components/subscription/live-billing-view";
import { CommunityBillingFrame } from "./billing-frame";

export function MembershipClient({ idOrSlug }: { idOrSlug: string }) {
  return (
    <CommunityBillingFrame idOrSlug={idOrSlug}>
      {(community) => <LiveBillingView scope="COMMUNITY" communityId={community.id} />}
    </CommunityBillingFrame>
  );
}
