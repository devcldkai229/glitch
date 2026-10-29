import type { Metadata } from "next";

import { CommunityShell } from "@/components/community/community-shell";
import { DiscoverView } from "@/components/community/discover-view";

export const metadata: Metadata = {
  title: "Discover communities",
  description: "Explore GLITCH communities — fixture preview.",
};

export default function DiscoverCommunitiesPage() {
  return (
    <CommunityShell title="Discover">
      <DiscoverView />
    </CommunityShell>
  );
}
