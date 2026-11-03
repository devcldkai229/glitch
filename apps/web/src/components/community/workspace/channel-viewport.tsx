"use client";

import { useEffect } from "react";
import { Radio, Wifi, WifiOff } from "lucide-react";

import { ChannelHeader } from "@/components/community/workspace/channel-header";
import { ChannelMessageList } from "@/components/community/workspace/channel-message-list";
import { CommunityContextPanel } from "@/components/community/workspace/community-context-panel";
import { MediaLightbox } from "@/components/community/workspace/media-lightbox";
import { MessageComposer } from "@/components/community/workspace/message-composer";
import { MessageRevisionsDialog } from "@/components/community/workspace/message-revisions-dialog";
import { PinnedMessageBanner } from "@/components/community/workspace/pinned-message-banner";
import { ThreadPanel } from "@/components/community/workspace/thread-panel";
import { Button } from "@/components/ui/button";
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
  const clearUnread = useCommunityWorkspaceStore((s) => s.clearChannelUnread);
  const openThreadId = useCommunityWorkspaceStore((s) => s.openThreadId);
  const setOpenThreadId = useCommunityWorkspaceStore((s) => s.setOpenThreadId);
  const setContextPanel = useCommunityWorkspaceStore((s) => s.setContextPanel);
  const simulatedOffline = useCommunityWorkspaceStore((s) => s.simulatedOffline);
  const setSimulatedOffline = useCommunityWorkspaceStore(
    (s) => s.setSimulatedOffline,
  );
  const jumpToMessage = useCommunityWorkspaceStore((s) => s.jumpToMessage);
  const ensureBundle = useCommunityWorkspaceStore((s) => s.ensureBundle);
  const bundleFromStore = useCommunityWorkspaceStore(
    (s) => s.bundles[community.id],
  );
  const bundle = bundleFromStore ?? ensureBundle(community.id);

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

  useEffect(() => {
    if (typeof window === "undefined") return;
    const hash = window.location.hash;
    if (!hash.startsWith("#msg-")) return;
    const id = hash.slice(5);
    const t = window.setTimeout(() => jumpToMessage(id), 80);
    return () => window.clearTimeout(t);
  }, [channelId, jumpToMessage]);

  if (!channel) {
    return (
      <div className="mx-auto flex min-h-[50vh] max-w-md flex-col items-center justify-center px-4 text-center">
        <h1 className="font-display text-xl font-semibold text-glitch-text">
          Channel unavailable
        </h1>
        <p className="mt-2 text-sm text-glitch-muted">
          This channel is hidden, deleted, or not part of your preview persona’s
          permissions. Private channel names are not shown when access is denied.
        </p>
      </div>
    );
  }

  const messages = messagesForChannel(bundle, channel.id);
  const pinned = messages.filter((m) => m.pinned && m.status !== "DELETED");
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

        <div className="flex items-center gap-2 border-b border-glitch-border/40 px-4 py-1.5">
          <p className="text-[10px] text-glitch-muted">
            Messaging · local fixture preview — not Messaging Service
          </p>
          <Button
            type="button"
            size="sm"
            variant="ghost"
            className="ml-auto h-7 gap-1 text-[10px] text-glitch-muted"
            onClick={() => setSimulatedOffline(!simulatedOffline)}
            title="SIMULATED CONNECTION — no WebSocket"
          >
            {simulatedOffline ? (
              <WifiOff className="size-3.5 text-amber-300" aria-hidden />
            ) : (
              <Wifi className="size-3.5" aria-hidden />
            )}
            {simulatedOffline ? "Simulated offline" : "Connected (sim)"}
          </Button>
        </div>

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
              communityId={community.id}
              channelId={channel.id}
              bundle={bundle}
              messages={messages}
              announcement={isAnnounce}
            />
            <MessageComposer channel={channel} communityId={community.id} />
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
      <MessageRevisionsDialog communityId={community.id} />
    </div>
  );
}
