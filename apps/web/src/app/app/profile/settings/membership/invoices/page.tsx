"use client";

import { SettingsLayout } from "@/components/profile/settings/settings-layout";
import { BillingTabs } from "@/components/subscription/billing-tabs";
import { InvoiceList } from "@/components/subscription/invoice-list";
import { useT } from "@/i18n/provider";

export default function ProfileMembershipInvoicesPage() {
  const t = useT();
  return (
    <SettingsLayout title={t("billingPages.invoices.title")}>
      <BillingTabs base="/app/profile/settings/membership" />
      <InvoiceList scope={{ type: "USER" }} base="/app/profile/settings/membership" />
    </SettingsLayout>
  );
}
