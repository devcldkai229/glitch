import type { Metadata } from "next";
import { Suspense } from "react";

import { ModerationClient } from "./moderation-client";
import { PageSkeleton } from "@/components/common/states";

type Props = { params: Promise<{ idOrSlug: string }> };

export async function generateMetadata({ params }: Props): Promise<Metadata> {
  const { idOrSlug } = await params;
  return { title: `Moderation · ${idOrSlug}` };
}

async function Body({ params }: Props) {
  const { idOrSlug } = await params;
  return <ModerationClient idOrSlug={idOrSlug} />;
}

export default function ModerationPage({ params }: Props) {
  return (
    <Suspense fallback={<PageSkeleton />}>
      <Body params={params} />
    </Suspense>
  );
}
