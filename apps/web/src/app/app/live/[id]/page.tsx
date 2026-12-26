import type { Metadata } from "next";
import { Suspense } from "react";

import { CommunityShell } from "@/components/community/community-shell";
import { PageSkeleton } from "@/components/common/states";
import { LiveWatchPage } from "@/components/live/live-watch-page";
import { getT } from "@/i18n/server";

type Props = { params: Promise<{ id: string }> };

export async function generateMetadata(): Promise<Metadata> {
  const t = await getT();
  return { title: t("live.title") };
}

async function Body({ params }: Props) {
  const { id } = await params;
  return <LiveWatchPage id={id} />;
}

/** Watch one broadcast (deep link). */
export default function LiveWatchRoute({ params }: Props) {
  return (
    <CommunityShell title="live.nav">
      <Suspense fallback={<PageSkeleton />}>
        <Body params={params} />
      </Suspense>
    </CommunityShell>
  );
}
