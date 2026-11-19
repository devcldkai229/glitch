import type { Metadata } from "next";
import { Suspense } from "react";

import { JoinRequestsClient } from "./join-requests-client";
import { PageSkeleton } from "@/components/common/states";

type Props = { params: Promise<{ idOrSlug: string }> };

export async function generateMetadata({ params }: Props): Promise<Metadata> {
  const { idOrSlug } = await params;
  return { title: `Join requests · ${idOrSlug}` };
}

async function Body({ params }: Props) {
  const { idOrSlug } = await params;
  return <JoinRequestsClient idOrSlug={idOrSlug} />;
}

export default function JoinRequestsPage({ params }: Props) {
  return (
    <Suspense fallback={<PageSkeleton />}>
      <Body params={params} />
    </Suspense>
  );
}
