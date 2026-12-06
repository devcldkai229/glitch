"use client";

import { SettingsLayout } from "@/components/profile/settings/settings-layout";
import { BillingTabs } from "@/components/subscription/billing-tabs";
import { UsagePanel } from "@/components/subscription/usage-panel";
import { useT } from "@/i18n/provider";

export default function ProfileMembershipUsagePage() {
  const t = useT();
  return (
    <SettingsLayout title={t("billingPages.tabs.usage")}>
      <BillingTabs base="/app/profile/settings/membership" />
      <UsagePanel scope={{ type: "USER" }} />
    </SettingsLayout>
  );
}
