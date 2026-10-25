"use client";

import { AccountPanel } from "@/components/profile/settings/account-panel";
import { SettingsLayout } from "@/components/profile/settings/settings-layout";

export default function AccountSettingsPage() {
  return (
    <SettingsLayout title="Account Management">
      <AccountPanel />
    </SettingsLayout>
  );
}
