import type { Metadata } from "next";
import { Suspense } from "react";

import { ManagePageClient } from "./manage-client";
import { getT } from "@/i18n/server";
import { PageSkeleton } from "@/components/common/states";

type Props = { params: Promise<{ idOrSlug: string }> };

// No params here: a URL-dependent title keeps the route out of the shared prefetch shell
// (Next 16.4 "URL data in generateMetadata()"). The page heading shows the community name.
export async function generateMetadata(): Promise<Metadata> {
  const t = await getT();
  return { title: t("meta.manage") };
}

async function Body({ params }: Props) {
  const { idOrSlug } = await params;
  return <ManagePageClient idOrSlug={idOrSlug} />;
}

export default function ManagePage({ params }: Props) {
  return (
    <Suspense
      fallback={
        <PageSkeleton />
      }
    >
      <Body params={params} />
    </Suspense>
  );
}
