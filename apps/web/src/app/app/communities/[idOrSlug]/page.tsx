import type { Metadata } from "next";
import { Suspense } from "react";

import { CommunityShell } from "@/components/community/community-shell";
import { CommunityDetailView } from "@/components/community/community-detail-view";

type Props = { params: Promise<{ idOrSlug: string }> };

export async function generateMetadata({ params }: Props): Promise<Metadata> {
  const { idOrSlug } = await params;
  return {
    title: `Community · ${idOrSlug}`,
    description: "Community preview — fixture data only.",
  };
}

async function CommunityDetailBody({ params }: Props) {
  const { idOrSlug } = await params;
  return (
    <CommunityShell title="Community">
      <CommunityDetailView idOrSlug={idOrSlug} />
    </CommunityShell>
  );
}

export default function CommunityDetailPage({ params }: Props) {
  return (
    <Suspense
      fallback={
        <div className="flex min-h-svh items-center justify-center bg-glitch-bg text-sm text-glitch-muted">
          Loading community…
        </div>
      }
    >
      <CommunityDetailBody params={params} />
    </Suspense>
  );
}
