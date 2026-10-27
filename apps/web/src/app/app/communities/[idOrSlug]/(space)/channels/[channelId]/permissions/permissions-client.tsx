"use client";

import { ChannelOverridesPanel } from "@/components/community/people/channel-overrides-panel";
import { useCommunityFromSlug } from "@/components/community/people/use-community-from-slug";

export function PermissionsClient({
  idOrSlug,
  channelId,
}: {
  idOrSlug: string;
  channelId: string;
}) {
  const community = useCommunityFromSlug(idOrSlug);
  if (!community) return null;
  return (
    <ChannelOverridesPanel community={community} channelId={channelId} />
  );
}
