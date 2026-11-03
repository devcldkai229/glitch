"use client";

import { use } from "react";

import { InvoiceLedger } from "@/components/subscription/invoice-ledger";
import { PreviewBanner } from "@/components/subscription/preview-banner";
import { useCommunityFromSlug } from "@/components/community/people/use-community-from-slug";
import { useSubscriptionPreviewStore } from "@/stores/subscription-preview-store";

export default function CommunityMembershipInvoicesPage({
  params,
}: {
  params: Promise<{ idOrSlug: string }>;
}) {
  const { idOrSlug } = use(params);
  const community = useCommunityFromSlug(idOrSlug);
  const canManage = useSubscriptionPreviewStore(
    (s) => s.canManageCommunityBilling,
  );
  const allInvoices = useSubscriptionPreviewStore((s) => s.invoices);
  const invoices = community
    ? allInvoices.filter(
        (i) =>
          i.subscriberType === "COMMUNITY" &&
          i.subscriberId === community.id,
      )
    : [];

  if (!community) {
    return (
      <p className="p-6 text-sm text-glitch-muted">Community not found.</p>
    );
  }

  if (!canManage) {
    return (
      <div className="space-y-4 p-6">
        <PreviewBanner />
        <h1 className="font-display text-xl text-glitch-text">
          {community.name} invoices
        </h1>
        <p className="max-w-md text-sm text-glitch-muted">
          Invoice history is limited to community owners in this preview.
          Members cannot open billing documents or simulate payments.
        </p>
      </div>
    );
  }

  return (
    <div className="space-y-4 p-6">
      <PreviewBanner>
        Simulated community invoices — DEMO only, not tax receipts.
      </PreviewBanner>
      <h1 className="font-display text-xl text-glitch-text">
        {community.name} invoices
      </h1>
      <InvoiceLedger
        invoices={invoices}
        detailHref={(id) =>
          `/app/communities/${community.slug}/settings/membership/invoices/${id}`
        }
      />
    </div>
  );
}
