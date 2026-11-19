"use client";

import { InvoiceDetailView } from "@/components/subscription/invoice-detail";
import { useCommunityFromSlug } from "@/components/community/people/use-community-from-slug";
import { useSubscriptionPreviewStore } from "@/stores/subscription-preview-store";

export function CommunityInvoiceDetailClient({
  idOrSlug,
  invoiceId,
}: {
  idOrSlug: string;
  invoiceId: string;
}) {
  const community = useCommunityFromSlug(idOrSlug);
  const invoice = useSubscriptionPreviewStore((s) =>
    s.invoices.find((i) => i.id === invoiceId),
  );

  if (!community) {
    return (
      <p className="p-6 text-sm text-glitch-muted">Community not found.</p>
    );
  }

  return (
    <div className="p-6">
      {invoice ? (
        <InvoiceDetailView
          invoice={invoice}
          backHref={`/app/communities/${community.slug}/settings/membership/invoices`}
        />
      ) : (
        <p className="text-sm text-glitch-muted">Invoice not found in preview.</p>
      )}
    </div>
  );
}
