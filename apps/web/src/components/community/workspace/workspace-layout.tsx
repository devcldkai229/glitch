"use client";

import type { ReactNode } from "react";
import { useEffect } from "react";

import { AppShell } from "@/components/app-shell/app-shell";
import { ErrorState, PageSkeleton } from "@/components/common/states";
import { ChannelTree } from "@/components/community/workspace/channel-tree";
import { CommunityNavHeader } from "@/components/community/workspace/community-nav-header";
import { SidebarResizer, useCommunitySidebarWidth } from "@/components/community/workspace/sidebar-resizer";
import { WorkspaceMobileNav } from "@/components/community/workspace/workspace-mobile-nav";
import type { CommunityWorld } from "@/data/community/types";
import { useWorkspaceHydrate } from "@/hooks/use-workspace-hydrate";
import { navToCommunityWorld } from "@/lib/community/nav-to-world";
import { useCommunityWorkspaceStore } from "@/stores/community-workspace-store";
import { useT } from "@/i18n/provider";

export function WorkspaceLayout({
  idOrSlug,
  children,
}: {
  idOrSlug: string;
  children: ReactNode;
}) {
  const t = useT();
  const hydrateFromApi = useCommunityWorkspaceStore((s) => s.hydrateFromApi);
  const lastNotice = useCommunityWorkspaceStore((s) => s.lastNotice);
  const conflictNotice = useCommunityWorkspaceStore((s) => s.conflictNotice);
  const hydrate = useWorkspaceHydrate(idOrSlug, true);

  useEffect(() => {
    if (!hydrate.data) return;
    hydrateFromApi(hydrate.data.nav.id, {
      categories: hydrate.data.categories,
      channels: hydrate.data.channels,
      permissions: hydrate.data.permissions,
    });
  }, [hydrate.data, hydrateFromApi]);

  if (hydrate.isLoading) {
    return (
      <AppShell title={t("workspace.community")}>
        <div className="w-full p-6">
          <PageSkeleton />
        </div>
        {/* The page mounts hidden meanwhile: its own queries start in parallel with
            the workspace's (no waterfall), and Next can validate the segment for
            instant navigation instead of reporting it as dropped. */}
        <div hidden>{children}</div>
      </AppShell>
    );
  }
  if (hydrate.isError || !hydrate.data) {
    return (
      <AppShell title={t("workspace.community")}>
        <div className="mx-auto flex min-h-[50vh] max-w-md flex-col items-center justify-center px-4">
          <ErrorState
            title={t("workspace.loadFailedTitle")}
            description={t("workspace.loadFailedBody")}
            onRetry={() => void hydrate.refetch()}
          />
        </div>
      </AppShell>
    );
  }

  const community = navToCommunityWorld(hydrate.data.nav);
  return (
    <WorkspaceChrome community={community} conflictNotice={conflictNotice} lastNotice={lastNotice}>
      {children}
    </WorkspaceChrome>
  );
}

function WorkspaceChrome({
  community,
  children,
  conflictNotice,
  lastNotice,
}: {
  community: CommunityWorld;
  children: ReactNode;
  conflictNotice: string | null;
  lastNotice: string | null;
}) {
  const sidebarWidth = useCommunitySidebarWidth();
  return (
    <AppShell title={community.name}>
        <div className="flex min-h-0 flex-1 flex-col overflow-hidden lg:flex-row">
          <aside
            style={{ width: sidebarWidth }}
            className="relative hidden shrink-0 flex-col border-r border-glitch-border/70 bg-glitch-surface/25 lg:flex"
          >
            <SidebarResizer />
            <CommunityNavHeader community={community} />
            <div className="min-h-0 flex-1 overflow-y-auto px-2 pt-3 pb-4 [scrollbar-width:none] [&::-webkit-scrollbar]:hidden">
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
            {/* Pages scroll here; the channel view fills it and scrolls its own message list. */}
            <div className="flex min-h-0 flex-1 flex-col overflow-y-auto">
              {children}
            </div>
          </div>
        </div>
    </AppShell>
  );
}
