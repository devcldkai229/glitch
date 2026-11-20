import type { Metadata } from "next";

import { CommunityShell } from "@/components/community/community-shell";
import { DiscoverView } from "@/components/community/discover-view";
import { getT } from "@/i18n/server";

export async function generateMetadata(): Promise<Metadata> {
  const t = await getT();
  return { title: t("meta.discover.title"), description: t("meta.discover.description") };
}

export default function DiscoverCommunitiesPage() {
  return (
    <CommunityShell title="nav.discover">
      <DiscoverView />
    </CommunityShell>
  );
}
