"use client";

import type { ReactNode } from "react";
import { useEffect } from "react";

import { AppShell } from "@/components/app-shell/app-shell";
import { CommunityPreviewProvider } from "@/components/community/community-preview-provider";
import { ChannelTree } from "@/components/community/workspace/channel-tree";
import { CommunityNavHeader } from "@/components/community/workspace/community-nav-header";
import { WorkspaceMobileNav } from "@/components/community/workspace/workspace-mobile-nav";
import { getHomeDataset } from "@/data/home/home-fixtures";
import { useCommunityPreviewStore } from "@/stores/community-preview-store";
import { useCommunityWorkspaceStore } from "@/stores/community-workspace-store";

export function WorkspaceLayout({
  idOrSlug,
  children,
}: {
  idOrSlug: string;
  children: ReactNode;
}) {
  const dataset = getHomeDataset("returning");
  const getBySlug = useCommunityPreviewStore((s) => s.getBySlug);
  const getById = useCommunityPreviewStore((s) => s.getById);
  const ensureBundle = useCommunityWorkspaceStore((s) => s.ensureBundle);
  const lastNotice = useCommunityWorkspaceStore((s) => s.lastNotice);
  const conflictNotice = useCommunityWorkspaceStore((s) => s.conflictNotice);

  const community = getBySlug(idOrSlug) ?? getById(idOrSlug);

  useEffect(() => {
    if (community) ensureBundle(community.id);
  }, [community, ensureBundle]);

  if (!community) {
    return (
      <AppShell dataset={dataset} title="Community">
        <CommunityPreviewProvider>
          <div className="mx-auto flex min-h-[50vh] max-w-md flex-col items-center justify-center px-4 text-center">
            <h1 className="font-display text-xl font-semibold text-glitch-text">
              Community not found
            </h1>
            <p className="mt-2 text-sm text-glitch-muted">
              No workspace matches “{idOrSlug}”.
            </p>
          </div>
        </CommunityPreviewProvider>
      </AppShell>
    );
  }

  return (
    <AppShell dataset={dataset} title={community.name}>
      <CommunityPreviewProvider>
        <div className="flex min-h-0 flex-1 flex-col overflow-hidden lg:flex-row">
          <aside className="hidden w-[280px] shrink-0 flex-col border-r border-glitch-border/80 bg-glitch-surface/20 lg:flex">
            <CommunityNavHeader community={community} />
            <div className="min-h-0 flex-1 overflow-y-auto px-2 pb-4 [scrollbar-width:none] [&::-webkit-scrollbar]:hidden">
              <ChannelTree community={community} />
            </div>
          </aside>

          <div className="flex min-h-0 min-w-0 flex-1 flex-col">
            <div className="flex items-center gap-2 border-b border-glitch-border/80 px-3 py-2 lg:hidden">
              <WorkspaceMobileNav community={community} />
              <span className="truncate font-display text-sm font-semibold text-glitch-text">
                {community.name}
              </span>
            </div>
            {(conflictNotice || lastNotice) && (
              <p
                className="shrink-0 border-b border-glitch-border/60 bg-glitch-surface/50 px-4 py-2 text-xs text-glitch-muted"
                role="status"
              >
                {conflictNotice ?? lastNotice}
              </p>
            )}
            <div className="flex min-h-0 flex-1 flex-col overflow-hidden">
              {children}
            </div>
          </div>
        </div>
      </CommunityPreviewProvider>
    </AppShell>
  );
}
