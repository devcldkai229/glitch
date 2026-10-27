import type { Metadata } from "next";
import { Suspense } from "react";

import { OverviewPageClient } from "./overview-client";

type Props = { params: Promise<{ idOrSlug: string }> };

export async function generateMetadata({ params }: Props): Promise<Metadata> {
  const { idOrSlug } = await params;
  return {
    title: `Overview · ${idOrSlug}`,
    description: "Community workspace overview — fixture preview.",
  };
}

async function Body({ params }: Props) {
  const { idOrSlug } = await params;
  return <OverviewPageClient idOrSlug={idOrSlug} />;
}

export default function OverviewPage({ params }: Props) {
  return (
    <Suspense
      fallback={
        <div className="flex min-h-[40vh] items-center justify-center text-sm text-glitch-muted">
          Loading overview…
        </div>
      }
    >
      <Body params={params} />
    </Suspense>
  );
}
