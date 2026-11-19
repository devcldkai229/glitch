"use client";

import { AppearancePanel } from "@/components/profile/settings/appearance-panel";
import { SettingsLayout } from "@/components/profile/settings/settings-layout";
import { useT } from "@/i18n/provider";

export default function AppearanceSettingsPage() {
  const t = useT();
  return (
    <SettingsLayout title={t("settings.appearance.title")}>
      <AppearancePanel />
    </SettingsLayout>
  );
}
