"use client";

import { ChannelOverridesPanel } from "@/components/community/people/channel-overrides-panel";
import { useCommunityFromSlug } from "@/components/community/people/use-community-from-slug";
import { useWorkspaceHydrate } from "@/hooks/use-workspace-hydrate";
import { isCommunityLive } from "@/lib/community/community-data-source";
import { navToCommunityWorld } from "@/lib/community/nav-to-world";

export function PermissionsClient({
  idOrSlug,
  channelId,
}: {
  idOrSlug: string;
  channelId: string;
}) {
  const live = isCommunityLive();
  const fixtureCommunity = useCommunityFromSlug(idOrSlug);
  const hydrate = useWorkspaceHydrate(idOrSlug, live);

  if (!live) {
    if (!fixtureCommunity) return null;
    return (
      <ChannelOverridesPanel
        community={fixtureCommunity}
        channelId={channelId}
      />
    );
  }

  if (hydrate.isLoading) {
    return (
      <div className="flex min-h-[40vh] items-center justify-center text-sm text-glitch-muted">
        Loading…
      </div>
    );
  }

  if (hydrate.isError || !hydrate.data) {
    return (
      <div className="mx-auto max-w-md px-4 py-10 text-center text-sm text-glitch-muted">
        {hydrate.error instanceof Error
          ? hydrate.error.message
          : "Could not load workspace."}
      </div>
    );
  }

  return (
    <ChannelOverridesPanel
      community={navToCommunityWorld(hydrate.data.nav)}
      channelId={channelId}
    />
  );
}
