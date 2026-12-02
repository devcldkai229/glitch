"use client";

import { SettingsLayout } from "@/components/profile/settings/settings-layout";
import { ActivityTimeline } from "@/components/subscription/activity-timeline";
import { BillingTabs } from "@/components/subscription/billing-tabs";
import { useT } from "@/i18n/provider";

export default function ProfileMembershipActivityPage() {
  const t = useT();
  return (
    <SettingsLayout title={t("billingPages.tabs.activity")}>
      <BillingTabs base="/app/profile/settings/membership" />
      <ActivityTimeline scope={{ type: "USER" }} />
    </SettingsLayout>
  );
}
