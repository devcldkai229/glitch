"use client";

import { PreferencesPanel } from "@/components/profile/settings/preferences-panel";
import { SettingsLayout } from "@/components/profile/settings/settings-layout";

export default function PrivacySettingsPage() {
  return (
    <SettingsLayout title="Privacy & Preferences">
      <PreferencesPanel />
    </SettingsLayout>
  );
}
