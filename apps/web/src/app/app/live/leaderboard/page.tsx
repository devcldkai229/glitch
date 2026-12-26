import type { Metadata } from "next";

import { CommunityShell } from "@/components/community/community-shell";
import { LeaderboardPage } from "@/components/live/leaderboard";
import { getT } from "@/i18n/server";

export async function generateMetadata(): Promise<Metadata> {
  const t = await getT();
  return { title: t("live.engage.leaderboard") };
}

/** GLITCH Live gift leaderboards: today and this week (GL-ADR-046). */
export default function LiveLeaderboardPage() {
  return (
    <CommunityShell title="live.nav">
      <LeaderboardPage />
    </CommunityShell>
  );
}
