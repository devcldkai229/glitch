import { Suspense } from "react";

import { CommunityInvoiceDetailClient } from "./invoice-detail-client";
import { PageSkeleton } from "@/components/common/states";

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
      fallback={<PageSkeleton />}
    >
      <Body params={params} />
    </Suspense>
  );
}
