"use client";

import { InvoiceDetail } from "@/components/subscription/invoice-detail";
import { CommunityBillingFrame } from "../../billing-frame";

export function CommunityInvoiceDetailClient({ idOrSlug, invoiceId }: { idOrSlug: string; invoiceId: string }) {
  return (
    <CommunityBillingFrame idOrSlug={idOrSlug} showTabs={false}>
      {(community, base) => (
        <InvoiceDetail invoiceId={invoiceId} scope={{ type: "COMMUNITY", id: community.id }} backHref={`${base}/invoices`} />
      )}
    </CommunityBillingFrame>
  );
}
