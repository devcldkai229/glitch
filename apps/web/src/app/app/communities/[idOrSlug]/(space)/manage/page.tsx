import type { Metadata } from "next";
import { Suspense } from "react";

import { ManagePageClient } from "./manage-client";

type Props = { params: Promise<{ idOrSlug: string }> };

export async function generateMetadata({ params }: Props): Promise<Metadata> {
  const { idOrSlug } = await params;
  return {
    title: `Manage · ${idOrSlug}`,
    description: "Channel and category management — local preview.",
  };
}

async function Body({ params }: Props) {
  const { idOrSlug } = await params;
  return <ManagePageClient idOrSlug={idOrSlug} />;
}

export default function ManagePage({ params }: Props) {
  return (
    <Suspense
      fallback={
        <div className="flex min-h-[40vh] items-center justify-center text-sm text-glitch-muted">
          Loading manage…
        </div>
      }
    >
      <Body params={params} />
    </Suspense>
  );
}
