import { Suspense } from "react";

import { CommunityInvoiceDetailClient } from "./invoice-detail-client";

type Props = { params: Promise<{ idOrSlug: string; invoiceId: string }> };

async function Body({ params }: Props) {
  const { idOrSlug, invoiceId } = await params;
  return (
    <CommunityInvoiceDetailClient idOrSlug={idOrSlug} invoiceId={invoiceId} />
  );
}

export default function CommunityInvoiceDetailPage({ params }: Props) {
  return (
    <Suspense
      fallback={<div className="p-8 text-sm text-glitch-muted">Loading…</div>}
    >
      <Body params={params} />
    </Suspense>
  );
}
