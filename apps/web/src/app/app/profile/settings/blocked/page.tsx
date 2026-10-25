"use client";

import { BlockedUsersPanel } from "@/components/profile/settings/blocked-users-panel";
import { SettingsLayout } from "@/components/profile/settings/settings-layout";

export default function BlockedSettingsPage() {
  return (
    <SettingsLayout title="Blocked Users">
      <BlockedUsersPanel />
    </SettingsLayout>
  );
}
