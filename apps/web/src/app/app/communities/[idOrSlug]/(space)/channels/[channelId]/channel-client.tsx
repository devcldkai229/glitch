"use client";

import { ChannelViewport } from "@/components/community/workspace/channel-viewport";
import { useCommunityPreviewStore } from "@/stores/community-preview-store";

export function ChannelPageClient({
  idOrSlug,
  channelId,
}: {
  idOrSlug: string;
  channelId: string;
}) {
  const getBySlug = useCommunityPreviewStore((s) => s.getBySlug);
  const getById = useCommunityPreviewStore((s) => s.getById);
  const community = getBySlug(idOrSlug) ?? getById(idOrSlug);
  if (!community) return null;
  return <ChannelViewport community={community} channelId={channelId} />;
}
