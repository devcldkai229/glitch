"use client";

import { SettingsLayout } from "@/components/profile/settings/settings-layout";
import { LiveBillingView } from "@/components/subscription/live-billing-view";

export default function ProfileMembershipPage() {
  return (
    <SettingsLayout title="Membership">
      <LiveBillingView scope="USER" />
    </SettingsLayout>
  );
}
