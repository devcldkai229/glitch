import type { Metadata } from "next";
import { Suspense } from "react";

import { CommunityShell } from "@/components/community/community-shell";
import { PageSkeleton } from "@/components/common/states";
import { CollectionPage } from "@/components/glints/collections";
import { getT } from "@/i18n/server";

type Props = { params: Promise<{ id: string }> };

export async function generateMetadata(): Promise<Metadata> {
  const t = await getT();
  return { title: t("glints.collections.title") };
}

async function Body({ params }: Props) {
  const { id } = await params;
  return <CollectionPage id={id} />;
}

/** One Collab or Trail (deep link); Publishing decides what the viewer sees. */
export default function CollectionRoute({ params }: Props) {
  return (
    <CommunityShell title="glints.nav">
      <Suspense fallback={<PageSkeleton />}>
        <Body params={params} />
      </Suspense>
    </CommunityShell>
  );
}
