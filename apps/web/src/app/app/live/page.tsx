import type { Metadata } from "next";
import { Suspense } from "react";

import { CommunityShell } from "@/components/community/community-shell";
import { LiveDiscovery } from "@/components/live/discover/live-discovery";
import { getT } from "@/i18n/server";

export async function generateMetadata(): Promise<Metadata> {
  const t = await getT();
  return { title: t("live.title"), description: t("live.subtitle") };
}

/** GLITCH Live: Live Discovery (GL-ADR-044) — explore before joining. */
export default function LivePage() {
  return (
    <CommunityShell title="live.nav">
      <Suspense fallback={null}>
        <LiveDiscovery />
      </Suspense>
    </CommunityShell>
  );
}
