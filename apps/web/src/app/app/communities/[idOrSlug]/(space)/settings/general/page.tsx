import type { Metadata } from "next";
import { Suspense } from "react";

import { GeneralClient } from "./general-client";

type Props = { params: Promise<{ idOrSlug: string }> };

export async function generateMetadata({ params }: Props): Promise<Metadata> {
  const { idOrSlug } = await params;
  return { title: `General · ${idOrSlug}` };
}

async function Body({ params }: Props) {
  const { idOrSlug } = await params;
  return <GeneralClient idOrSlug={idOrSlug} />;
}

export default function GeneralSettingsPage({ params }: Props) {
  return (
    <Suspense fallback={<div className="p-8 text-sm text-glitch-muted">Loading…</div>}>
      <Body params={params} />
    </Suspense>
  );
}
