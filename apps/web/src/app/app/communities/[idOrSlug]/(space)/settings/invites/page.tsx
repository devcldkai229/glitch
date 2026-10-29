import type { Metadata } from "next";
import { Suspense } from "react";

import { InvitesClient } from "./invites-client";

type Props = { params: Promise<{ idOrSlug: string }> };

export async function generateMetadata({ params }: Props): Promise<Metadata> {
  const { idOrSlug } = await params;
  return { title: `Invites · ${idOrSlug}` };
}

async function Body({ params }: Props) {
  const { idOrSlug } = await params;
  return <InvitesClient idOrSlug={idOrSlug} />;
}

export default function InvitesSettingsPage({ params }: Props) {
  return (
    <Suspense fallback={<div className="p-8 text-sm text-glitch-muted">Loading…</div>}>
      <Body params={params} />
    </Suspense>
  );
}
