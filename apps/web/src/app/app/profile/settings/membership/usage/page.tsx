"use client";

import { UsageStudioView } from "@/components/subscription/usage-studio-view";
import { SettingsLayout } from "@/components/profile/settings/settings-layout";
import { DEMO_USER_ID } from "@/data/subscription/types";

export default function ProfileMembershipUsagePage() {
  return (
    <SettingsLayout title="Membership usage">
      <UsageStudioView
        subscriberType="USER"
        subscriberId={DEMO_USER_ID}
        backHref="/app/profile/settings/membership"
        title="Personal usage & limits"
      />
    </SettingsLayout>
  );
}
