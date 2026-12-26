import type { Metadata } from "next";
import { Suspense } from "react";

import { CommunityShell } from "@/components/community/community-shell";
import { PageSkeleton } from "@/components/common/states";
import { LiveStudio } from "@/components/live/live-studio";
import { getT } from "@/i18n/server";

export async function generateMetadata(): Promise<Metadata> {
  const t = await getT();
  return { title: t("live.studio") };
}

/** Host studio: set up, preflight, go live, end. */
export default function LiveStudioPage() {
  return (
    <CommunityShell title="live.nav">
      <Suspense fallback={<PageSkeleton />}>
        <LiveStudio />
      </Suspense>
    </CommunityShell>
  );
}
