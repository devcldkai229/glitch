"use client";

import { BlockedUsersPanel } from "@/components/profile/settings/blocked-users-panel";
import { SettingsLayout } from "@/components/profile/settings/settings-layout";
import { useT } from "@/i18n/provider";

export default function BlockedSettingsPage() {
  const t = useT();
  return (
    <SettingsLayout title={t("settings.nav.blocked")}>
      <BlockedUsersPanel />
    </SettingsLayout>
  );
}
