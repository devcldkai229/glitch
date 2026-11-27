"use client";

import { useEffect, useRef, useState } from "react";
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
import { ReconnectBanner } from "@/components/realtime/reconnect-banner";
import { SyncProgressNotice } from "@/components/realtime/sync-progress-notice";
import { Button } from "@/components/ui/button";
import { VoiceStage } from "@/components/voice/voice-stage";
import { messagesForChannel } from "@/lib/community/workspace-selectors";
import type { CommunityWorld } from "@/data/community/types";
import { findChannel } from "@/lib/community/channel-tree";
import { canViewChannel } from "@/lib/community/permissions";
import { useT } from "@/i18n/provider";
import { useLiveChannel } from "@/hooks/messaging/use-live-messaging";
import { useMessagingCan } from "@/hooks/messaging/use-messaging-can";
import { useCommunityWorkspaceStore } from "@/stores/community-workspace-store";

export function ChannelViewport({
  community,
  channelId,
}: {
  community: CommunityWorld;
  channelId: string;
}) {
  const can = useMessagingCan();
  const t = useT();
  const clearUnread = useCommunityWorkspaceStore((s) => s.clearChannelUnread);
  const openThreadId = useCommunityWorkspaceStore((s) => s.openThreadId);
  const setOpenThreadId = useCommunityWorkspaceStore((s) => s.setOpenThreadId);
  const connectionState = useCommunityWorkspaceStore((s) => s.connectionState);
  const setConnectionState = useCommunityWorkspaceStore(
    (s) => s.setConnectionState,
  );
  const jumpToMessage = useCommunityWorkspaceStore((s) => s.jumpToMessage);
  const loadAroundMessage = useCommunityWorkspaceStore((s) => s.loadAroundMessage);
  const aroundRequested = useRef<string | null>(null);
  const [voiceChatOpen, setVoiceChatOpen] = useState(false);
  const ensureBundle = useCommunityWorkspaceStore((s) => s.ensureBundle);
  const bundleFromStore = useCommunityWorkspaceStore(
    (s) => s.bundles[community.id],
  );
  const bundle = bundleFromStore ?? ensureBundle(community.id);
  // The Community tree is already filtered by the server for this user.
  const channel = findChannel(bundle, channelId, (ch) => canViewChannel(can, ch));
  const resolvedChannelId = channel?.id;
  const liveChannel = useLiveChannel(community.id, resolvedChannelId);
  const newestSeq = useCommunityWorkspaceStore((s) =>
    resolvedChannelId
      ? (s.bundles[community.id]?.messages ?? []).reduce(
          (max, m) =>
            m.channelId === resolvedChannelId && !m.sendState ? Math.max(max, m.seq ?? 0) : max,
          0,
        )
      : 0,
  );

  // On open and whenever a newer server message arrives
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
    // A search result can be older than the loaded page: ?seq=N loads around it once.
    const seq = Number(new URLSearchParams(window.location.search).get("seq"));
    if (resolvedChannelId && Number.isSafeInteger(seq) && seq > 0 && aroundRequested.current !== id
      && !document.getElementById(`msg-${id}`)) {
      aroundRequested.current = id;
      // Older pages do not move newestSeq, so jump once the page has rendered.
      void loadAroundMessage(community.id, resolvedChannelId, seq).then(() => {
        window.setTimeout(() => {
          if (document.getElementById(`msg-${id}`)) jumpToMessage(id);
        }, 120);
      });
    }
    const timer = window.setTimeout(() => {
      if (!document.getElementById(`msg-${id}`)) return; // not loaded yet
      jumpToMessage(id);
      // Jump once: later messages must not pull the view back.
      window.history.replaceState(null, "", window.location.pathname + window.location.search);
    }, 80);
    return () => window.clearTimeout(timer);
    // History arrives after mount: try again once newer messages land.
  }, [channelId, jumpToMessage, newestSeq, loadAroundMessage, community.id, resolvedChannelId]);

  if (!channel) {
    return (
      <div className="mx-auto flex min-h-[50vh] max-w-md flex-col items-center justify-center px-4 text-center">
        <h1 className="font-display text-xl font-semibold text-glitch-text">
          {t("workspace.channelUnavailable")}
        </h1>
        <p className="mt-2 text-sm text-glitch-muted">{t("workspace.channelUnavailableBody")}</p>
      </div>
    );
  }

  const messages = messagesForChannel(bundle, channel.id);
  // Pins come from #20 (they may be older than the loaded page).
  const pinned = (bundle.pinnedByChannel?.[channel.id] ?? []).filter((m) => m.status !== "DELETED");
  const isLive = channel.channelType === "LIVE";
  const isAnnounce = channel.channelType === "ANNOUNCEMENT";
  const isVoice = channel.channelType === "VOICE";
  const parentThread = openThreadId
    ? messages.find((m) => m.id === openThreadId) ??
      bundle.messages.find((m) => m.id === openThreadId)
    : undefined;
  const accessRevoked = connectionState === "ACCESS_REVOKED";

  const chatView = accessRevoked ? (
            <AccessRevokedState channelName={channel.name} />
          ) : liveChannel.loading ? (
            <div
              className="flex flex-1 items-center justify-center gap-2 text-sm text-glitch-muted"
              role="status"
            >
              <Loader2 className="size-4 motion-safe:animate-spin" aria-hidden />
              {t("workspace.loadingMessages")}
            </div>
          ) : liveChannel.error && messages.length === 0 ? (
            <div className="flex flex-1 flex-col items-center justify-center gap-3 px-4 text-center">
              <p className="text-sm text-glitch-text">{liveChannel.error}</p>
              <Button type="button" size="sm" variant="outline" onClick={liveChannel.retry}>
                {t("common.retry")}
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
          );

  return (
    <div className="flex h-full min-h-0 flex-1">
      <div className="flex min-h-0 min-w-0 flex-1 flex-col bg-glitch-bg">
        <ChannelHeader
          community={community}
          channel={channel}
          pinnedCount={pinned.length}
        />

        <ReconnectBanner
          state={connectionState}
          onRetry={() => setConnectionState("CONNECTED")}
        />
        <SyncProgressNotice state={connectionState} />

        {isLive ? (
          <div className="flex flex-1 flex-col items-center justify-center px-4 py-16 text-center">
            <Radio className="mb-4 size-12 text-glitch-accent/80" aria-hidden />
            <h2 className="font-display text-2xl font-semibold text-glitch-text">
              {t("workspace.liveSoonTitle")}
            </h2>
            <p className="mt-3 max-w-md text-sm text-glitch-muted">{t("workspace.liveSoonBody")}</p>
          </div>
        ) : isVoice ? (
          <div className="relative flex min-h-0 flex-1">
            <VoiceStage
              community={community}
              channel={channel}
              chatOpen={voiceChatOpen}
              onToggleChat={() => setVoiceChatOpen((v) => !v)}
            />
            {voiceChatOpen ? (
              <section
                aria-label={t("voice.chat")}
                className="flex w-full max-w-[380px] min-w-0 flex-col border-l border-glitch-border/70 max-lg:absolute max-lg:inset-y-0 max-lg:right-0 max-lg:z-20 max-lg:bg-glitch-bg"
              >
                {chatView}
              </section>
            ) : null}
          </div>
        ) : (
          chatView
        )}
      </div>

      {parentThread && !accessRevoked ? (
        <ThreadPanel bundle={bundle} parent={parentThread} />
      ) : !accessRevoked && !(isVoice && voiceChatOpen) ? (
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
