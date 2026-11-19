import { Suspense } from "react";

import { ProfileInvoiceDetailClient } from "./invoice-detail-client";
import { PageSkeleton } from "@/components/common/states";

type Props = { params: Promise<{ invoiceId: string }> };

async function Body({ params }: Props) {
  const { invoiceId } = await params;
  return <ProfileInvoiceDetailClient invoiceId={invoiceId} />;
}

export default function ProfileInvoiceDetailPage({ params }: Props) {
  return (
    <Suspense
      fallback={<PageSkeleton />}
    >
      <Body params={params} />
    </Suspense>
  );
}
