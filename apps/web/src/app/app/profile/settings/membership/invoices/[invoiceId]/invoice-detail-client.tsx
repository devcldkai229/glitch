"use client";

import { SettingsLayout } from "@/components/profile/settings/settings-layout";
import { InvoiceDetail } from "@/components/subscription/invoice-detail";
import { useT } from "@/i18n/provider";

export function ProfileInvoiceDetailClient({ invoiceId }: { invoiceId: string }) {
  const t = useT();
  return (
    <SettingsLayout title={t("billingPages.invoices.title")}>
      <InvoiceDetail invoiceId={invoiceId} scope={{ type: "USER" }} backHref="/app/profile/settings/membership/invoices" />
    </SettingsLayout>
  );
}
