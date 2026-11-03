import { Suspense } from "react";

import { ProfileInvoiceDetailClient } from "./invoice-detail-client";

type Props = { params: Promise<{ invoiceId: string }> };

async function Body({ params }: Props) {
  const { invoiceId } = await params;
  return <ProfileInvoiceDetailClient invoiceId={invoiceId} />;
}

export default function ProfileInvoiceDetailPage({ params }: Props) {
  return (
    <Suspense
      fallback={<div className="p-8 text-sm text-glitch-muted">Loading…</div>}
    >
      <Body params={params} />
    </Suspense>
  );
}
