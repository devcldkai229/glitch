"use client";

import { useMemo, type ReactNode } from "react";

import { AppShell } from "@/components/app-shell/app-shell";
import { CommunityPreviewProvider } from "@/components/community/community-preview-provider";
import { getHomeDataset } from "@/data/home/home-fixtures";
import { useHomeDatasetLive } from "@/hooks/use-home-dataset-live";

/**
 * App chrome for Community CE01 routes under /app/*.
 * Rail communities overlay from #6 when live; otherwise home fixtures.
 */
export function CommunityShell({
  title,
  children,
}: {
  title: string;
  children: ReactNode;
}) {
  const base = useMemo(() => getHomeDataset("returning"), []);
  const dataset = useHomeDatasetLive(base);
  return (
    <AppShell dataset={dataset} title={title}>
      <CommunityPreviewProvider>
        <div className="min-h-0 flex-1 overflow-y-auto">{children}</div>
      </CommunityPreviewProvider>
    </AppShell>
  );
}
