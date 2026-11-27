import type { Metadata } from "next";
import { Suspense } from "react";

import { CommunityShell } from "@/components/community/community-shell";
import { CommunityDetailView } from "@/components/community/community-detail-view";
import { getT } from "@/i18n/server";
import { PageSkeleton } from "@/components/common/states";

type Props = { params: Promise<{ idOrSlug: string }> };

// No params here: a URL-dependent title keeps the route out of the shared prefetch shell
// (Next 16.4 "URL data in generateMetadata()"). The page heading shows the community name.
export async function generateMetadata(): Promise<Metadata> {
  const t = await getT();
  return { title: t("meta.community") };
}

async function CommunityDetailBody({ params }: Props) {
  const { idOrSlug } = await params;
  return (
    <CommunityShell title="meta.community">
      <CommunityDetailView idOrSlug={idOrSlug} />
    </CommunityShell>
  );
}

export default function CommunityDetailPage({ params }: Props) {
  return (
    <Suspense
      fallback={
        <PageSkeleton />
      }
    >
      <CommunityDetailBody params={params} />
    </Suspense>
  );
}
