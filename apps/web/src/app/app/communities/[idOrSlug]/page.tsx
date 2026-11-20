import type { Metadata } from "next";
import { Suspense } from "react";

import { CommunityShell } from "@/components/community/community-shell";
import { CommunityDetailView } from "@/components/community/community-detail-view";
import { getT } from "@/i18n/server";
import { PageSkeleton } from "@/components/common/states";

type Props = { params: Promise<{ idOrSlug: string }> };

export async function generateMetadata({ params }: Props): Promise<Metadata> {
  const { idOrSlug } = await params;
  const t = await getT();
  return { title: t("meta.withName", { label: t("meta.community"), name: idOrSlug }) };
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
