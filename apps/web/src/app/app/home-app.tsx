"use client";

import { useMemo } from "react";
import { useSearchParams } from "next/navigation";

import { AppShell } from "@/components/app-shell/app-shell";
import { HomePage } from "@/components/home/home-page";
import { LiveHome } from "@/components/home/live-home";
import { useT } from "@/i18n/provider";
import { isCommunityLive } from "@/lib/community/community-data-source";
import { isProfileLive } from "@/lib/profile/profile-client";
import { getHomeDataset } from "@/data/home/home-fixtures";
import { useHomeDatasetLive } from "@/hooks/use-home-dataset-live";
import { useHomeUserLive } from "@/hooks/use-home-user-live";

/**
 * Client Home entry so `?view=new` can switch fixtures without blocking
 * static prerender of the /app segment.
 * Live overlays: Identity /me user + Community #6 rail.
 */
export function HomeApp() {
  const searchParams = useSearchParams();
  const view = searchParams.get("view") === "new" ? "new" : "returning";
  const base = useMemo(() => getHomeDataset(view), [view]);
  const withUser = useHomeUserLive(base);
  const dataset = useHomeDatasetLive(withUser);

  const t = useT();
  // Live data when the account services are live; the fixture hub stays for offline UI.
  const live = isCommunityLive() && isProfileLive();
  return (
    <AppShell dataset={dataset} title={t("nav.home")}>
      {live ? <LiveHome /> : <HomePage dataset={dataset} />}
    </AppShell>
  );
}
