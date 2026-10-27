import type { Metadata } from "next";
import { Suspense } from "react";

import { AppearanceClient } from "./appearance-client";

type Props = { params: Promise<{ idOrSlug: string }> };

export async function generateMetadata({ params }: Props): Promise<Metadata> {
  const { idOrSlug } = await params;
  return { title: `Appearance · ${idOrSlug}` };
}

async function Body({ params }: Props) {
  const { idOrSlug } = await params;
  return <AppearanceClient idOrSlug={idOrSlug} />;
}

export default function AppearanceSettingsPage({ params }: Props) {
  return (
    <Suspense fallback={<div className="p-8 text-sm text-glitch-muted">Loading…</div>}>
      <Body params={params} />
    </Suspense>
  );
}
