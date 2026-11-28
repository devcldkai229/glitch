import type { Metadata } from "next";

import { CommunityShell } from "@/components/community/community-shell";
import { DiscoverHub } from "@/components/discovery/discover-hub";
import { getT } from "@/i18n/server";

export async function generateMetadata(): Promise<Metadata> {
  const t = await getT();
  return { title: t("meta.discover.title"), description: t("meta.discover.description") };
}

/** Discover hub (GL-ADR-033). */
export default function DiscoverPage() {
  return (
    <CommunityShell title="nav.discover">
      <DiscoverHub />
    </CommunityShell>
  );
}
