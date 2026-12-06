"use client";

import { SettingsLayout } from "@/components/profile/settings/settings-layout";
import { BillingTabs } from "@/components/subscription/billing-tabs";
import { LiveBillingView } from "@/components/subscription/live-billing-view";
import { useT } from "@/i18n/provider";

export default function ProfileMembershipPage() {
  const t = useT();
  return (
    <SettingsLayout title={t("settings.nav.membership")}>
      <BillingTabs base="/app/profile/settings/membership" />
      <LiveBillingView scope="USER" />
    </SettingsLayout>
  );
}
