"use client";

import { useEffect } from "react";
import { Loader2, Radio } from "lucide-react";

import { ChannelHeader } from "@/components/community/workspace/channel-header";
import { ChannelMessageList } from "@/components/community/workspace/channel-message-list";
import { CommunityContextPanel } from "@/components/community/workspace/community-context-panel";
import { MediaLightbox } from "@/components/community/workspace/media-lightbox";
import { MessageComposer } from "@/components/community/workspace/message-composer";
import { MessageRevisionsDialog } from "@/components/community/workspace/message-revisions-dialog";
import { PinnedMessageBanner } from "@/components/community/workspace/pinned-message-banner";
import { ThreadPanel } from "@/components/community/workspace/thread-panel";
import { AccessRevokedState } from "@/components/realtime/access-revoked-state";
import { PreviewStateSwitcher } from "@/components/realtime/preview-state-switcher";
import { ReconnectBanner } from "@/components/realtime/reconnect-banner";
import { SyncProgressNotice } from "@/components/realtime/sync-progress-notice";
import { Button } from "@/components/ui/button";
import { messagesForChannel } from "@/data/community/workspace-fixtures";
import type { CommunityWorld } from "@/data/community/types";
import { findChannel } from "@/lib/community/channel-tree";
import { MESSAGING_CONNECTION_STATES } from "@/lib/community/messaging-connection";
import {
  canSendInChannel,
  canViewChannel,
  hasEffectiveCapability,
} from "@/lib/community/permissions";
import { useLiveChannel } from "@/hooks/messaging/use-live-messaging";
import { isMessagingLive } from "@/lib/messaging/messaging-data-source";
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
  const connectionState = useCommunityWorkspaceStore((s) => s.connectionState);
  const setConnectionState = useCommunityWorkspaceStore(
    (s) => s.setConnectionState,
  );
  const runCatchUpDemo = useCommunityWorkspaceStore((s) => s.runCatchUpDemo);
  const runEventConsistencyDemo = useCommunityWorkspaceStore(
    (s) => s.runEventConsistencyDemo,
  );
  const jumpToMessage = useCommunityWorkspaceStore((s) => s.jumpToMessage);
  const ensureBundle = useCommunityWorkspaceStore((s) => s.ensureBundle);
  const bundleFromStore = useCommunityWorkspaceStore(
    (s) => s.bundles[community.id],
  );
  const bundle = bundleFromStore ?? ensureBundle(community.id);
  const liveBits = useCommunityWorkspaceStore((s) => s.livePermissionBits);
  const messagingLive = isMessagingLive();

  // Live: the Community tree is already filtered by the server for this user.
  const channel = findChannel(bundle, channelId, (ch) =>
    messagingLive
      ? ch.state !== "DELETED" && hasEffectiveCapability(persona, liveBits, "VIEW_CHANNEL")
      : canViewChannel(persona, ch),
  );
  const resolvedChannelId = channel?.id;
  const liveChannel = useLiveChannel(community.id, resolvedChannelId);
  const newestSeq = useCommunityWorkspaceStore((s) =>
    messagingLive && resolvedChannelId
      ? (s.bundles[community.id]?.messages ?? []).reduce(
          (max, m) =>
            m.channelId === resolvedChannelId && !m.sendState ? Math.max(max, m.seq ?? 0) : max,
          0,
        )
      : 0,
  );

  // Fixture: on open. Live: also whenever a newer server message arrives
  // (#21: the store debounces 1s and only sends forward progress).
  useEffect(() => {
    if (!resolvedChannelId) return;
    clearUnread(community.id, resolvedChannelId);
  }, [resolvedChannelId, community.id, clearUnread, newestSeq]);

  useEffect(() => {
    setOpenThreadId(null);
  }, [channelId, setOpenThreadId]);

  useEffect(() => {
    if (typeof window === "undefined") return;
    const hash = window.location.hash;
    if (!hash.startsWith("#msg-")) return;
    const id = hash.slice(5);
    const t = window.setTimeout(() => {
      if (messagingLive && !document.getElementById(`msg-${id}`)) return; // not loaded yet
      jumpToMessage(id);
      // Jump once: later messages must not pull the view back.
      if (messagingLive) window.history.replaceState(null, "", window.location.pathname + window.location.search);
    }, 80);
    return () => window.clearTimeout(t);
    // Live history arrives after mount: try again once newer messages land.
  }, [channelId, jumpToMessage, newestSeq, messagingLive]);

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
  // Live pins come from #20 (they may be older than the loaded page).
  const pinned = messagingLive
    ? (bundle.pinnedByChannel?.[channel.id] ?? []).filter((m) => m.status !== "DELETED")
    : messages.filter((m) => m.pinned && m.status !== "DELETED");
  const canSend = messagingLive
    ? channel.state !== "ARCHIVED" &&
      channel.state !== "DELETED" &&
      hasEffectiveCapability(persona, liveBits, "SEND_MESSAGES")
    : canSendInChannel(persona, channel);
  const isLive = channel.channelType === "LIVE";
  const isAnnounce = channel.channelType === "ANNOUNCEMENT";
  const parentThread = openThreadId
    ? messages.find((m) => m.id === openThreadId) ??
      bundle.messages.find((m) => m.id === openThreadId)
    : undefined;
  const accessRevoked = connectionState === "ACCESS_REVOKED";

  return (
    <div className="flex h-full min-h-0 flex-1">
      <div className="flex min-h-0 min-w-0 flex-1 flex-col bg-glitch-bg">
        <ChannelHeader
          community={community}
          channel={channel}
          pinnedCount={pinned.length}
        />

        {messagingLive ? null : (
        <div className="flex flex-wrap items-center gap-1.5 border-b border-glitch-border/40 px-3 py-1.5 sm:px-4">
          <p className="text-[10px] text-glitch-muted">
            Messaging · local fixture — not Messaging Service
          </p>
          <div className="ml-auto flex max-w-full flex-wrap items-center gap-1">
            <PreviewStateSwitcher
              states={MESSAGING_CONNECTION_STATES}
              value={connectionState}
              onChange={(state) => {
                if (state === "CATCHING_UP") {
                  runCatchUpDemo(community.id, channel.id);
                } else {
                  setConnectionState(state);
                }
              }}
            />
            <Button
              type="button"
              size="sm"
              variant="ghost"
              className="h-6 text-[9px] text-glitch-muted"
              onClick={() =>
                runEventConsistencyDemo(community.id, channel.id)
              }
            >
              §8 demo
            </Button>
          </div>
        </div>
        )}

        <ReconnectBanner
          state={connectionState}
          onRetry={() => setConnectionState("CONNECTED")}
        />
        <SyncProgressNotice state={connectionState} />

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
        ) : accessRevoked ? (
          <AccessRevokedState channelName={channel.name} />
        ) : liveChannel.loading ? (
          <div
            className="flex flex-1 items-center justify-center gap-2 text-sm text-glitch-muted"
            role="status"
          >
            <Loader2 className="size-4 motion-safe:animate-spin" aria-hidden />
            Loading messages…
          </div>
        ) : liveChannel.error && messages.length === 0 ? (
          <div className="flex flex-1 flex-col items-center justify-center gap-3 px-4 text-center">
            <p className="text-sm text-glitch-text">{liveChannel.error}</p>
            <Button type="button" size="sm" variant="outline" onClick={liveChannel.retry}>
              Try again
            </Button>
          </div>
        ) : (
          <>
            <PinnedMessageBanner
              pinned={pinned}
              communityId={community.id}
              members={bundle.members}
            />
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

      {parentThread && !accessRevoked ? (
        <ThreadPanel bundle={bundle} parent={parentThread} />
      ) : !accessRevoked ? (
        <CommunityContextPanel
          bundle={bundle}
          channel={channel}
          pinned={pinned}
        />
      ) : null}

      <MediaLightbox />
      <MessageRevisionsDialog communityId={community.id} />
    </div>
  );
}
