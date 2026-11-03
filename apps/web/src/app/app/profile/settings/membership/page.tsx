"use client";

import { PersonalHubView } from "@/components/subscription/personal-hub-view";
import { SettingsLayout } from "@/components/profile/settings/settings-layout";

export default function ProfileMembershipPage() {
  return (
    <SettingsLayout title="Membership">
      <PersonalHubView />
    </SettingsLayout>
  );
}
