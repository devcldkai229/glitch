import type { Metadata } from "next";
import { Suspense } from "react";

import { MembershipClient } from "./membership-client";

type Props = { params: Promise<{ idOrSlug: string }> };

export async function generateMetadata({ params }: Props): Promise<Metadata> {
  const { idOrSlug } = await params;
  return { title: `Membership · ${idOrSlug}` };
}

async function Body({ params }: Props) {
  const { idOrSlug } = await params;
  return <MembershipClient idOrSlug={idOrSlug} />;
}

export default function CommunityMembershipPage({ params }: Props) {
  return (
    <Suspense
      fallback={<div className="p-8 text-sm text-glitch-muted">Loading…</div>}
    >
      <Body params={params} />
    </Suspense>
  );
}
