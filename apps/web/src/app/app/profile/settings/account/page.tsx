"use client";

import { AccountPanel } from "@/components/profile/settings/account-panel";
import { SettingsLayout } from "@/components/profile/settings/settings-layout";
import { useT } from "@/i18n/provider";

export default function AccountSettingsPage() {
  const t = useT();
  return (
    <SettingsLayout title={t("settings.nav.account")}>
      <AccountPanel />
    </SettingsLayout>
  );
}
