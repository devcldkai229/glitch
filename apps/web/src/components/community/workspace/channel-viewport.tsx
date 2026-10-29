"use client";

import { useEffect } from "react";
import { Radio } from "lucide-react";

import { ChannelHeader } from "@/components/community/workspace/channel-header";
import { ChannelMessageList } from "@/components/community/workspace/channel-message-list";
import { CommunityContextPanel } from "@/components/community/workspace/community-context-panel";
import { MediaLightbox } from "@/components/community/workspace/media-lightbox";
import { MessageComposer } from "@/components/community/workspace/message-composer";
import { PinnedMessageBanner } from "@/components/community/workspace/pinned-message-banner";
import { ThreadPanel } from "@/components/community/workspace/thread-panel";
import { messagesForChannel } from "@/data/community/workspace-fixtures";
import type { CommunityWorld } from "@/data/community/types";
import { findChannel } from "@/lib/community/channel-tree";
import {
  canSendInChannel,
  canViewChannel,
} from "@/lib/community/permissions";
import { useCommunityWorkspaceStore } from "@/stores/community-workspace-store";

export function ChannelViewport({
  community,
  channelId,
}: {
  community: CommunityWorld;
  channelId: string;
}) {
  const persona = useCommunityWorkspaceStore((s) => s.persona);
  const ensureBundle = useCommunityWorkspaceStore((s) => s.ensureBundle);
  const clearUnread = useCommunityWorkspaceStore((s) => s.clearChannelUnread);
  const openThreadId = useCommunityWorkspaceStore((s) => s.openThreadId);
  const setOpenThreadId = useCommunityWorkspaceStore((s) => s.setOpenThreadId);
  const setContextPanel = useCommunityWorkspaceStore((s) => s.setContextPanel);

  const bundle = ensureBundle(community.id);
  const channel = findChannel(bundle, channelId, (ch) =>
    canViewChannel(persona, ch),
  );

  useEffect(() => {
    if (channel) clearUnread(community.id, channel.id);
  }, [channel, community.id, clearUnread]);

  useEffect(() => {
    setOpenThreadId(null);
  }, [channelId, setOpenThreadId]);

  useEffect(() => {
    if (typeof window !== "undefined" && window.innerWidth >= 1440) {
      setContextPanel("members");
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps -- open members once on wide desktop
  }, []);

  if (!channel) {
    return (
      <div className="mx-auto flex min-h-[50vh] max-w-md flex-col items-center justify-center px-4 text-center">
        <h1 className="font-display text-xl font-semibold text-glitch-text">
          Channel unavailable
        </h1>
        <p className="mt-2 text-sm text-glitch-muted">
          This channel is hidden, deleted, or not part of your preview persona’s
          permissions.
        </p>
      </div>
    );
  }

  const messages = messagesForChannel(bundle, channel.id);
  const pinned = messages.filter((m) => m.pinned);
  const canSend = canSendInChannel(persona, channel);
  const isLive = channel.channelType === "LIVE";
  const isAnnounce = channel.channelType === "ANNOUNCEMENT";
  const parentThread = openThreadId
    ? messages.find((m) => m.id === openThreadId) ??
      bundle.messages.find((m) => m.id === openThreadId)
    : undefined;

  return (
    <div className="flex h-full min-h-0 flex-1">
      <div className="flex min-h-0 min-w-0 flex-1 flex-col bg-[#0d1015]">
        <ChannelHeader
          community={community}
          channel={channel}
          pinnedCount={pinned.length}
        />

        {isLive ? (
          <div className="flex flex-1 flex-col items-center justify-center px-4 py-16 text-center">
            <Radio className="mb-4 size-12 text-glitch-accent/80" aria-hidden />
            <h2 className="font-display text-2xl font-semibold text-glitch-text">
              Live channel shell
            </h2>
            <p className="mt-3 max-w-md text-sm text-glitch-muted">
              Scheduled / idle preview only. Live streaming is not available in
              this frontend fixture — no fabricated participants or media
              sessions.
            </p>
            {canSend ? (
              <p className="mt-4 text-xs text-glitch-accent">
                START_LIVE granted for this persona — UI affordance only.
              </p>
            ) : null}
          </div>
        ) : (
          <>
            <PinnedMessageBanner pinned={pinned} />
            <ChannelMessageList
              bundle={bundle}
              messages={messages}
              announcement={isAnnounce}
            />
            <MessageComposer channel={channel} />
          </>
        )}
      </div>

      {parentThread ? (
        <ThreadPanel bundle={bundle} parent={parentThread} />
      ) : (
        <CommunityContextPanel
          bundle={bundle}
          channel={channel}
          pinned={pinned}
        />
      )}

      <MediaLightbox />
    </div>
  );
}
