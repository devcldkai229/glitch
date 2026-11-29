import type { Metadata } from "next";
import { Suspense } from "react";

import { GlintsPageClient } from "./glints-client";
import { getT } from "@/i18n/server";
import { PageSkeleton } from "@/components/common/states";

type Props = { params: Promise<{ idOrSlug: string }> };

// No params here (Next 16.4 "URL data in generateMetadata()").
export async function generateMetadata(): Promise<Metadata> {
  const t = await getT();
  return { title: t("glints.tabs.news") };
}

async function Body({ params }: Props) {
  const { idOrSlug } = await params;
  return <GlintsPageClient idOrSlug={idOrSlug} />;
}

export default function CommunityGlintsPage({ params }: Props) {
  return (
    <Suspense fallback={<PageSkeleton />}>
      <Body params={params} />
    </Suspense>
  );
}
