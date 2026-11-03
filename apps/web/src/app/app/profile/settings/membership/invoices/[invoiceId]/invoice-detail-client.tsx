"use client";

import { InvoiceDetailView } from "@/components/subscription/invoice-detail";
import { SettingsLayout } from "@/components/profile/settings/settings-layout";
import { useSubscriptionPreviewStore } from "@/stores/subscription-preview-store";

export function ProfileInvoiceDetailClient({
  invoiceId,
}: {
  invoiceId: string;
}) {
  const invoice = useSubscriptionPreviewStore((s) =>
    s.invoices.find((i) => i.id === invoiceId),
  );

  return (
    <SettingsLayout title="Invoice">
      {invoice ? (
        <InvoiceDetailView
          invoice={invoice}
          backHref="/app/profile/settings/membership/invoices"
        />
      ) : (
        <p className="text-sm text-glitch-muted">Invoice not found in preview.</p>
      )}
    </SettingsLayout>
  );
}
