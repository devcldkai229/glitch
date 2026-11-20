"use client";

import { useCommunityFromSlug } from "@/components/community/people/use-community-from-slug";
import { ChannelViewport } from "@/components/community/workspace/channel-viewport";

export function ChannelPageClient({ idOrSlug, channelId }: { idOrSlug: string; channelId: string }) {
  const community = useCommunityFromSlug(idOrSlug);
  if (!community) return null;
  return <ChannelViewport community={community} channelId={channelId} />;
}
