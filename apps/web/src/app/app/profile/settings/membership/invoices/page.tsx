"use client";

import { InvoiceLedger } from "@/components/subscription/invoice-ledger";
import { PreviewBanner } from "@/components/subscription/preview-banner";
import { SettingsLayout } from "@/components/profile/settings/settings-layout";
import { DEMO_USER_ID } from "@/data/subscription/types";
import { useSubscriptionPreviewStore } from "@/stores/subscription-preview-store";

export default function ProfileMembershipInvoicesPage() {
  const allInvoices = useSubscriptionPreviewStore((s) => s.invoices);
  const invoices = allInvoices.filter(
    (i) => i.subscriberType === "USER" && i.subscriberId === DEMO_USER_ID,
  );

  return (
    <SettingsLayout title="Invoices">
      <div className="space-y-4">
        <PreviewBanner>
          Simulated invoice ledger only — not tax documents.
        </PreviewBanner>
        <InvoiceLedger
          invoices={invoices}
          detailHref={(id) =>
            `/app/profile/settings/membership/invoices/${id}`
          }
        />
      </div>
    </SettingsLayout>
  );
}
