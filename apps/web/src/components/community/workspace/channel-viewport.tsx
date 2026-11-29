"use client";

import { useEffect, useRef, useState } from "react";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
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
import { GlintFeed } from "@/components/glints/glint-feed";
import { VoiceStage } from "@/components/voice/voice-stage";
import { memberById, messagesForChannel } from "@/lib/community/workspace-selectors";
import { useReadStates } from "@/hooks/messaging/use-read-states";
import { useShellUser } from "@/hooks/use-shell-user";
import { toast } from "sonner";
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
  // Chat | Glints (GL-ADR-038): the Glints tab lives in the URL (?tab=glints).
  const search = useSearchParams();
  const router = useRouter();
  const pathname = usePathname();
  const tab = search.get("tab") === "glints" ? "glints" : "chat";
  const setTab = (next: "chat" | "glints") => {
    const q = new URLSearchParams(search.toString());
    if (next === "glints") q.set("tab", "glints");
    else q.delete("tab");
    router.replace(q.size ? `${pathname}?${q}` : pathname, { scroll: false });
  };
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

  const isVoiceChannel = channel?.channelType === "VOICE";
  // A voice channel's chat is read only while its panel is open: until then
  // its messages stay unread (badge on the Chat button and in the sidebar).
  const chatVisible = !isVoiceChannel || voiceChatOpen;

  // On open and whenever a newer server message arrives
  // (#21: the store debounces 1s and only sends forward progress).
  useEffect(() => {
    if (!resolvedChannelId || !chatVisible) return;
    clearUnread(community.id, resolvedChannelId);
  }, [resolvedChannelId, community.id, clearUnread, newestSeq, chatVisible]);

  const voiceReadState = useReadStates(isVoiceChannel && resolvedChannelId ? [resolvedChannelId] : []);
  const chatUnread = isVoiceChannel && resolvedChannelId && !voiceChatOpen ? (voiceReadState[resolvedChannelId]?.unread ?? 0) : 0;

  // New messages while the voice chat is closed: a small toast (bottom right)
  // with the author and the start of the message, and "Open chat".
  const me = useShellUser();
  const toastedSeq = useRef<number | null>(null);
  useEffect(() => {
    if (!isVoiceChannel || !resolvedChannelId) return;
    if (toastedSeq.current === null || voiceChatOpen) {
      toastedSeq.current = newestSeq; // baseline: history already on screen / read
      return;
    }
    if (newestSeq <= toastedSeq.current) return;
    const from = toastedSeq.current;
    toastedSeq.current = newestSeq;
    const fresh = messagesForChannel(bundle, resolvedChannelId)
      .filter((m) => (m.seq ?? 0) > from && !m.sendState && m.authorId !== me?.id && m.status !== "DELETED")
      .slice(-3);
    for (const m of fresh) {
      const name = memberById(bundle, m.authorId)?.displayName ?? t("workspace.member");
      const text = m.body?.trim()
        ? m.body.trim().slice(0, 120)
        : m.sticker
          ? t("voice.chatToast.sticker")
          : m.attachments.length > 0
            ? t("voice.chatToast.attachment")
            : "";
      toast(t("voice.chatToast.title", { name, channel: channel?.name ?? "" }), {
        id: `voice-chat-${m.id}`,
        description: text,
        action: { label: t("voice.chatToast.open"), onClick: () => setVoiceChatOpen(true) },
      });
    }
  }, [newestSeq, isVoiceChannel, resolvedChannelId, voiceChatOpen, bundle, me?.id, t, channel?.name]);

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
  const glintsTab = !isLive && !isVoice && !accessRevoked;
  const showGlints = glintsTab && tab === "glints";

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

        {glintsTab ? (
          <div role="tablist" aria-label={t("glints.tabs.label")} className="flex gap-1 border-b border-glitch-border/70 px-4">
            {(["chat", "glints"] as const).map((k) => (
              <button
                key={k}
                type="button"
                role="tab"
                aria-selected={tab === k}
                onClick={() => setTab(k)}
                className={
                  "-mb-px border-b-2 px-3 py-2 text-sm outline-none focus-visible:ring-2 focus-visible:ring-glitch-accent " +
                  (tab === k ? "border-glitch-accent text-glitch-text" : "border-transparent text-glitch-muted hover:text-glitch-text")
                }
              >
                {k === "chat" ? t("glints.tabs.chat") : t("glints.tabs.glints")}
              </button>
            ))}
          </div>
        ) : null}

        {showGlints ? (
          <div className="min-h-0 flex-1 overflow-y-auto">
            <div className="mx-auto w-full max-w-2xl px-4 py-5">
              <GlintFeed
                surface={`channels/${channel.id}/glints`}
                empty={{ title: t("glints.empty.channel"), body: t("glints.empty.channelBody") }}
                composer={can("PUBLISH_GLINTS") ? { origin: "CHANNEL", channelId: channel.id, communityId: community.id } : undefined}
                manage={can("MANAGE_GLINTS") ? { surface: { kind: "channel", id: channel.id }, canRemove: true } : undefined}
              />
            </div>
          </div>
        ) : isLive ? (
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
              chatUnread={chatUnread}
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
