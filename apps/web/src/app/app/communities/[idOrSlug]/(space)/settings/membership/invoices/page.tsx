"use client";

import { use } from "react";

import { InvoiceList } from "@/components/subscription/invoice-list";
import { CommunityBillingFrame } from "../billing-frame";

export default function CommunityMembershipInvoicesPage({ params }: { params: Promise<{ idOrSlug: string }> }) {
  const { idOrSlug } = use(params);
  return (
    <CommunityBillingFrame idOrSlug={idOrSlug}>
      {(community, base) => <InvoiceList scope={{ type: "COMMUNITY", id: community.id }} base={base} />}
    </CommunityBillingFrame>
  );
}
