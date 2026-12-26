import type { Metadata } from "next";
import { Suspense } from "react";

import { QaClient } from "./qa-client";
import { PageSkeleton } from "@/components/common/states";
import { getT } from "@/i18n/server";

type Props = { params: Promise<{ idOrSlug: string }> };

// No params here: a URL-dependent title keeps the route out of the shared prefetch shell
// (Next 16.4 "URL data in generateMetadata()"). The page heading names the feature.
export async function generateMetadata(): Promise<Metadata> {
  const t = await getT();
  return { title: t("meta.qa") };
}

async function Body({ params }: Props) {
  const { idOrSlug } = await params;
  return <QaClient idOrSlug={idOrSlug} />;
}

export default function QaSettingsPage({ params }: Props) {
  return (
    <Suspense fallback={<PageSkeleton />}>
      <Body params={params} />
    </Suspense>
  );
}
