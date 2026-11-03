"use client";

import { PreviewBanner } from "@/components/subscription/preview-banner";
import { StatusTimeline } from "@/components/subscription/status-timeline";
import { SettingsLayout } from "@/components/profile/settings/settings-layout";
import { DEMO_USER_ID } from "@/data/subscription/types";
import { currentSubscription } from "@/lib/subscription/selectors";
import { useSubscriptionPreviewStore } from "@/stores/subscription-preview-store";

export default function ProfileMembershipActivityPage() {
  const state = useSubscriptionPreviewStore();
  const sub = currentSubscription(state, "USER", DEMO_USER_ID);
  const transitions = state.transitions.filter(
    (t) => sub && t.subscriptionId === sub.id,
  );

  return (
    <SettingsLayout title="Membership activity">
      <div className="space-y-4">
        <PreviewBanner />
        <StatusTimeline transitions={transitions} />
      </div>
    </SettingsLayout>
  );
}
