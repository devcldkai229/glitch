"use client";

import { PreferencesPanel } from "@/components/profile/settings/preferences-panel";
import { SettingsLayout } from "@/components/profile/settings/settings-layout";
import { useT } from "@/i18n/provider";

export default function PrivacySettingsPage() {
  const t = useT();
  return (
    <SettingsLayout title={t("settings.nav.privacy")}>
      <PreferencesPanel />
    </SettingsLayout>
  );
}
