"use client";

import { SettingsLayout } from "@/components/profile/settings/settings-layout";
import { LiveBillingView } from "@/components/subscription/live-billing-view";
import { useT } from "@/i18n/provider";

export default function ProfileMembershipPage() {
  const t = useT();
  return (
    <SettingsLayout title={t("settings.nav.membership")}>
      <LiveBillingView scope="USER" />
    </SettingsLayout>
  );
}
