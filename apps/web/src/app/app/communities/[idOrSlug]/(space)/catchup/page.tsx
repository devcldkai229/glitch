import type { Metadata } from "next";
import { Suspense } from "react";

import { CatchupPageClient } from "./catchup-client";
import { getT } from "@/i18n/server";
import { PageSkeleton } from "@/components/common/states";

type Props = { params: Promise<{ idOrSlug: string }> };

export async function generateMetadata(): Promise<Metadata> {
  const t = await getT();
  return { title: t("meta.catchup") };
}

async function Body({ params }: Props) {
  const { idOrSlug } = await params;
  return <CatchupPageClient idOrSlug={idOrSlug} />;
}

export default function CatchupPage({ params }: Props) {
  return (
    <Suspense fallback={<PageSkeleton />}>
      <Body params={params} />
    </Suspense>
  );
}
