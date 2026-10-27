"use client";

import type { ReactNode } from "react";

import { AppShell } from "@/components/app-shell/app-shell";
import { CommunityPreviewProvider } from "@/components/community/community-preview-provider";
import { getHomeDataset } from "@/data/home/home-fixtures";

/**
 * App chrome for Community CE01 routes under /app/*.
 * Uses home fixtures for shell user rail only — community data is separate.
 */
export function CommunityShell({
  title,
  children,
}: {
  title: string;
  children: ReactNode;
}) {
  const dataset = getHomeDataset("returning");
  return (
    <AppShell dataset={dataset} title={title}>
      <CommunityPreviewProvider>
        <div className="min-h-0 flex-1 overflow-y-auto">{children}</div>
      </CommunityPreviewProvider>
    </AppShell>
  );
}
