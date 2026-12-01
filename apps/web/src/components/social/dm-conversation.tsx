"use client";

import { useInfiniteQuery, useQueryClient, type InfiniteData } from "@tanstack/react-query";
import { useReducedMotion } from "motion/react";
import { ArrowDown, ArrowLeft, Loader2, UserPlus, UserRound } from "lucide-react";
import Link from "next/link";
import { useAppSession } from "@/hooks/use-app-session";
import { useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState } from "react";
import { toast } from "sonner";

import { MediaLightbox } from "@/components/community/workspace/media-lightbox";
import { TypingIndicator } from "@/components/community/workspace/typing-indicator";
import { UserAvatar } from "@/components/common/user-avatar";
import { UserProfileDialog } from "@/components/profile/user-profile-card";
import { DMComposer, type ComposerSend } from "@/components/social/dm-composer";
import {
  ConversationStart,
  DayDivider,
  DMMessageRow,
  PendingRow,
  sameEmoji,
  toggleReaction,
  UnreadDivider,
  type Pending,
} from "@/components/social/dm-message";
import { DMPinsButton } from "@/components/social/dm-pins";
import { DMThreadPanel } from "@/components/social/dm-thread-panel";
import { Button } from "@/components/ui/button";
import { dmDeniedText, useDM, useFriendActions, useFriendRelation } from "@/hooks/social/use-social";
import { usePresence } from "@/hooks/use-presence";
import { useT } from "@/i18n/provider";
import { MessagingError, messagingErrorText } from "@/lib/messaging/errors";
import { messagingApi, newClientMessageId } from "@/lib/messaging/live-client";
import { messagingQueryKeys } from "@/lib/messaging/query-keys";
import type { HistoryWire, MessageWire, ProfilesWire } from "@/lib/messaging/wire";
import { socialKeys } from "@/lib/social/client";
import { newDay, startsGroup, type DMPageWire } from "@/lib/social/types";
import { useRealtimeState } from "@/providers/realtime-provider";

const PAGE = 50;

/** History pages, newest first; `pageParam` is the before_seq cursor. */
function useDMHistory(id: string) {
  const rt = useRealtimeState();
  return useInfiniteQuery({
    // Prefix = messagingQueryKeys.history(id): the realtime invalidation for this
    // conversation (events on the user stream) refreshes it.
    queryKey: [...messagingQueryKeys.history(id), "dm"],
    queryFn: ({ pageParam }) => messagingApi.history(id, { limit: PAGE, before_seq: pageParam }),
    initialPageParam: undefined as number | undefined,
    getNextPageParam: (last: HistoryWire) => {
      if (last.items.length < PAGE) return undefined;
      return Math.min(...last.items.map((m) => m.seq));
    },
    // The socket drives freshness; poll slowly only while it is down.
    refetchInterval: rt === "open" ? false : 30_000,
    staleTime: 30_000,
    retry: 1,
  });
}

/** Loads the conversation, then mounts the view once per id (keyed). */
export function DMConversation({ id }: { id: string }) {
  const t = useT();
  const dm = useDM(id);
  if (dm.isError) {
    const gone = dm.error instanceof MessagingError && dm.error.status === 404;
    return (
      <div className="grid flex-1 place-items-center px-6 text-center">
        <div>
          <p className="font-display text-lg font-semibold text-glitch-text">{gone ? t("social.gone") : t("social.loadFailed")}</p>
          {gone ? <p className="mt-1 text-sm text-glitch-muted">{t("social.goneBody")}</p> : null}
          <div className="mt-4 flex justify-center gap-2">
            {!gone ? (
              <Button type="button" size="sm" variant="outline" onClick={() => void dm.refetch()}>
                {t("common.retry")}
              </Button>
            ) : null}
            <Link href="/app/messages" className="inline-flex h-8 items-center rounded-lg px-3 text-sm text-glitch-muted hover:bg-glitch-surface hover:text-glitch-text">
              {t("social.back")}
            </Link>
          </div>
        </div>
      </div>
    );
  }
  if (!dm.data) {
    return (
      <div className="flex flex-1 items-center justify-center gap-2 text-sm text-glitch-muted" role="status">
        <Loader2 className="size-4 motion-safe:animate-spin" aria-hidden />
        {t("social.loadingMessages")}
      </div>
    );
  }
  return <ConversationView key={id} id={id} initialUnreadSeq={dm.data.unread > 0 ? dm.data.last_read_seq + 1 : 0} />;
}

function ConversationView({ id, initialUnreadSeq }: { id: string; initialUnreadSeq: number }) {
  const t = useT();
  const qc = useQueryClient();
  const reduced = useReducedMotion();
  const { data: session } = useAppSession();
  const me = session?.userId ?? "";
  const dm = useDM(id);
  const history = useDMHistory(id);
  const peerId = dm.data?.peer_user_id;
  const relation = useFriendRelation(peerId);
  const presence = usePresence(peerId ? [peerId] : []);
  const [pending, setPending] = useState<Pending[]>([]);
  const [profileOpen, setProfileOpen] = useState(false);
  const [threadRootId, setThreadRootId] = useState<string | null>(null);
  const [highlight, setHighlight] = useState<string | null>(null);
  const scroller = useRef<HTMLDivElement>(null);
  const atBottom = useRef(true);
  const [showJump, setShowJump] = useState(false);
  const restore = useRef<{ height: number; top: number } | null>(null);
  const historyKey = useMemo(() => [...messagingQueryKeys.history(id), "dm"], [id]);

  const { messages, profiles } = useMemo(() => {
    const byId = new Map<string, MessageWire>();
    const profiles: ProfilesWire = { ...(dm.data?.profiles ?? {}) };
    for (const p of history.data?.pages ?? []) {
      for (const m of p.items) byId.set(m.id, m);
      Object.assign(profiles, p.profiles ?? {});
    }
    return { messages: [...byId.values()].sort((a, b) => a.seq - b.seq), profiles };
  }, [history.data, dm.data?.profiles]);

  const peer = peerId ? profiles[peerId] : undefined;
  const peerName = peer?.displayName ?? "…";
  const denied = dmDeniedText(t, dm.data?.can_send);
  const newestSeq = messages.length ? messages[messages.length - 1].seq : 0;
  // Fixed when the view mounts: the "New" divider does not jump while reading.
  const [unreadSeq] = useState(initialUnreadSeq);
  const threadRoot = threadRootId ? messages.find((m) => m.id === threadRootId) : undefined;
  const nameOf = useCallback(
    (userId: string | null) => (userId === me ? (profiles[me]?.displayName ?? t("social.you")) : (profiles[userId ?? ""]?.displayName ?? peerName)),
    [me, profiles, peerName, t],
  );

  // Mark read when a newer message is on screen (debounced, forward only).
  const readSent = useRef(0);
  useEffect(() => {
    if (!newestSeq || newestSeq <= readSent.current || document.visibilityState !== "visible") return;
    const timer = window.setTimeout(() => {
      readSent.current = newestSeq;
      void messagingApi.markRead(id, newestSeq).catch(() => {});
      // The inbox badge drops at once; the server event confirms it.
      qc.setQueryData<InfiniteData<DMPageWire>>(socialKeys.dms, (data) =>
        data
          ? { ...data, pages: data.pages.map((p) => ({ ...p, items: p.items.map((d) => (d.id === id ? { ...d, unread: 0, last_read_seq: newestSeq } : d)) })) }
          : data,
      );
      void qc.invalidateQueries({ queryKey: socialKeys.dmUnread });
    }, 600);
    return () => window.clearTimeout(timer);
  }, [id, newestSeq, qc]);

  // Stick to the bottom on new messages; keep position when older pages load.
  useLayoutEffect(() => {
    const el = scroller.current;
    if (!el) return;
    if (restore.current) {
      el.scrollTop = el.scrollHeight - restore.current.height + restore.current.top;
      restore.current = null;
      return;
    }
    if (atBottom.current) el.scrollTop = el.scrollHeight;
  }, [messages.length, pending.length]);

  const loadOlder = useCallback(() => {
    const el = scroller.current;
    if (!el || !history.hasNextPage || history.isFetchingNextPage) return;
    restore.current = { height: el.scrollHeight, top: el.scrollTop };
    void history.fetchNextPage();
  }, [history]);

  function onScroll() {
    const el = scroller.current;
    if (!el) return;
    const bottom = el.scrollHeight - el.scrollTop - el.clientHeight < 80;
    atBottom.current = bottom;
    setShowJump(!bottom);
    if (el.scrollTop < 200) loadOlder();
  }

  function jumpLatest() {
    scroller.current?.scrollTo({ top: scroller.current.scrollHeight, behavior: reduced ? "auto" : "smooth" });
  }

  /** Scroll to a message (a pin), loading older pages until it is on screen. */
  async function jumpTo(messageId: string) {
    for (let i = 0; i < 20 && !document.getElementById(`msg-${messageId}`); i++) {
      if (!history.hasNextPage) break;
      await history.fetchNextPage();
    }
    const el = document.getElementById(`msg-${messageId}`);
    if (!el) {
      toast.error(t("social.errGone"));
      return;
    }
    atBottom.current = false;
    el.scrollIntoView({ block: "center", behavior: reduced ? "auto" : "smooth" });
    setHighlight(messageId);
    window.setTimeout(() => setHighlight((h) => (h === messageId ? null : h)), 2000);
  }

  function updateMessage(messageId: string, fn: (m: MessageWire) => MessageWire) {
    qc.setQueryData<InfiniteData<HistoryWire>>(historyKey, (data) =>
      data ? { ...data, pages: data.pages.map((p) => ({ ...p, items: p.items.map((i) => (i.id === messageId ? fn(i) : i)) })) } : data,
    );
  }

  /** Append the server's copy to the newest page (dedup by id) so it never flickers. */
  function addToHistory(m: MessageWire, extra?: ProfilesWire) {
    qc.setQueryData<InfiniteData<HistoryWire>>(historyKey, (data) => {
      if (!data || data.pages.length === 0) return data;
      if (data.pages.some((p) => p.items.some((i) => i.id === m.id))) return data;
      const [first, ...rest] = data.pages;
      return { ...data, pages: [{ ...first, items: [m, ...first.items], profiles: { ...first.profiles, ...(extra ?? {}) } }, ...rest] };
    });
  }

  async function deliver(p: Pending) {
    setPending((list) => list.map((x) => (x.clientId === p.clientId ? { ...x, state: "sending" } : x)));
    try {
      const res = await messagingApi.send(id, {
        client_message_id: p.clientId,
        body: p.body,
        ...(p.stickerId ? { sticker_id: p.stickerId } : {}),
        ...(p.attachmentIds?.length ? { attachment_ids: p.attachmentIds } : {}),
      });
      addToHistory(res, res.profiles);
      setPending((list) => list.filter((x) => x.clientId !== p.clientId));
      void qc.invalidateQueries({ queryKey: socialKeys.dms });
    } catch (err) {
      setPending((list) => list.map((x) => (x.clientId === p.clientId ? { ...x, state: "failed" } : x)));
      if (err instanceof MessagingError && err.code.startsWith("DM_")) {
        void qc.invalidateQueries({ queryKey: socialKeys.dm(id) });
        toast.error(dmDeniedText(t, err.code.slice(3)) ?? t("social.errGeneric"));
      } else {
        toast.error(messagingErrorText(err));
      }
    }
  }

  function send(s: ComposerSend) {
    const p: Pending = {
      clientId: newClientMessageId(), body: s.body, sticker: s.sticker, stickerId: s.sticker?.id,
      attachmentIds: s.attachmentIds, fileNames: s.fileNames, state: "sending",
    };
    atBottom.current = true;
    setPending((list) => [...list, p]);
    void deliver(p);
  }

  async function react(m: MessageWire, emoji: string) {
    const mine = m.reactions.find((r) => sameEmoji(r.emoji, emoji))?.me ?? false;
    updateMessage(m.id, (i) => toggleReaction(i, emoji));
    try {
      await messagingApi.react(id, m.id, emoji, !mine);
    } catch (err) {
      toast.error(messagingErrorText(err));
      void qc.invalidateQueries({ queryKey: messagingQueryKeys.history(id) });
    }
  }

  async function togglePin(m: MessageWire) {
    updateMessage(m.id, (i) => ({ ...i, pinned: !m.pinned }));
    try {
      await messagingApi.pin(id, m.id, !m.pinned);
      toast.success(m.pinned ? t("social.unpinned") : t("social.pinnedToast"));
    } catch (err) {
      toast.error(messagingErrorText(err));
    } finally {
      void qc.invalidateQueries({ queryKey: messagingQueryKeys.pins(id) });
      void qc.invalidateQueries({ queryKey: messagingQueryKeys.history(id) });
    }
  }

  async function remove(m: MessageWire) {
    if (!window.confirm(t("social.deleteConfirm"))) return;
    try {
      await messagingApi.remove(id, m.id);
    } catch (err) {
      toast.error(messagingErrorText(err));
    } finally {
      void qc.invalidateQueries({ queryKey: messagingQueryKeys.history(id) });
    }
  }

  const online = peerId ? presence[peerId] : undefined;
  const rel = relation.data?.relation;

  return (
    <div className="flex min-h-0 flex-1">
      <div className="flex min-h-0 min-w-0 flex-1 flex-col">
        <header className="flex h-14 shrink-0 items-center gap-3 border-b border-glitch-border/70 px-3 sm:px-4">
          <Link
            href="/app/messages"
            className="grid size-9 place-items-center rounded-lg text-glitch-muted hover:bg-glitch-surface hover:text-glitch-text md:hidden"
            aria-label={t("social.back")}
          >
            <ArrowLeft className="size-5" aria-hidden />
          </Link>
          <button
            type="button"
            onClick={() => peer && setProfileOpen(true)}
            className="flex min-w-0 items-center gap-3 rounded-lg py-1 pr-2 text-left outline-none focus-visible:ring-2 focus-visible:ring-glitch-accent"
            aria-label={t("social.viewProfile")}
          >
            <UserAvatar name={peerName} dicebearSeed={peer?.avatarSeed} size="sm" status={online === undefined ? undefined : online ? "online" : "offline"} />
            <span className="min-w-0">
              <span className="block truncate text-sm font-semibold text-glitch-text">{peerName}</span>
              <span className="block truncate text-[12px] text-glitch-muted">
                {online === undefined ? (peer ? `@${peer.handle}` : "") : t(online ? "common.online" : "common.offline")}
              </span>
            </span>
          </button>
          <div className="ml-auto flex items-center gap-1.5">
            {peerId ? <FriendChip userId={peerId} relation={rel} /> : null}
            <DMPinsButton channelId={id} profiles={profiles} onJump={(mid) => void jumpTo(mid)} />
            <Button
              type="button"
              variant="ghost"
              size="icon-sm"
              onClick={() => peer && setProfileOpen(true)}
              aria-label={t("social.viewProfile")}
              title={t("social.viewProfile")}
              disabled={!peer}
            >
              <UserRound />
            </Button>
          </div>
        </header>

        <div className="relative min-h-0 flex-1">
          <div ref={scroller} onScroll={onScroll} className="h-full overflow-y-auto overscroll-contain pb-2 [scrollbar-width:thin]" role="log" aria-live="polite" aria-relevant="additions">
            {history.isPending ? (
              <div className="flex h-full items-center justify-center gap-2 text-sm text-glitch-muted" role="status">
                <Loader2 className="size-4 motion-safe:animate-spin" aria-hidden />
                {t("social.loadingMessages")}
              </div>
            ) : history.isError ? (
              <div className="flex h-full flex-col items-center justify-center gap-3 text-center">
                <p className="text-sm text-glitch-text">{messagingErrorText(history.error)}</p>
                <Button type="button" size="sm" variant="outline" onClick={() => void history.refetch()}>
                  {t("common.retry")}
                </Button>
              </div>
            ) : (
              <div className="flex min-h-full flex-col justify-end">
                {history.hasNextPage ? (
                  <div className="flex justify-center py-3">
                    <Button type="button" size="sm" variant="ghost" onClick={loadOlder} disabled={history.isFetchingNextPage}>
                      {history.isFetchingNextPage ? <Loader2 className="size-4 motion-safe:animate-spin" aria-hidden /> : null}
                      {t("social.loadOlder")}
                    </Button>
                  </div>
                ) : (
                  <ConversationStart name={peerName} seed={peer?.avatarSeed} handle={peer?.handle} friends={rel === "FRIENDS"} />
                )}
                <ol className="pt-2">
                  {messages.map((m, i) => {
                    const prev = messages[i - 1];
                    const day = newDay(prev?.created_at, m.created_at);
                    const head =
                      day ||
                      startsGroup(prev ? { authorId: prev.author_id ?? "", createdAt: prev.created_at } : undefined, {
                        authorId: m.author_id ?? "",
                        createdAt: m.created_at,
                      });
                    return (
                      <li key={m.id}>
                        {day ? <DayDivider iso={m.created_at} /> : null}
                        {unreadSeq > 0 && m.seq === unreadSeq && m.author_id !== me ? <UnreadDivider /> : null}
                        <DMMessageRow
                          m={m}
                          head={head}
                          mine={m.author_id === me}
                          name={nameOf(m.author_id)}
                          seed={profiles[m.author_id ?? ""]?.avatarSeed}
                          highlighted={highlight === m.id}
                          onReact={(e) => void react(m, e)}
                          onDelete={() => void remove(m)}
                          onPin={() => void togglePin(m)}
                          onThread={() => setThreadRootId(m.id)}
                        />
                      </li>
                    );
                  })}
                  {pending.map((p, i) => (
                    <li key={p.clientId}>
                      <PendingRow
                        p={p}
                        head={i === 0 && (messages.length === 0 || messages[messages.length - 1].author_id !== me)}
                        name={nameOf(me)}
                        seed={profiles[me]?.avatarSeed}
                        onRetry={() => void deliver(p)}
                      />
                    </li>
                  ))}
                </ol>
              </div>
            )}
          </div>
          {showJump ? (
            <button
              type="button"
              onClick={jumpLatest}
              className="absolute right-4 bottom-3 flex items-center gap-1.5 rounded-full border border-glitch-border/70 bg-glitch-surface px-3 py-1.5 text-xs font-semibold text-glitch-text shadow-lg hover:bg-glitch-surface-2"
            >
              <ArrowDown className="size-3.5" aria-hidden />
              {t("social.jumpLatest")}
            </button>
          ) : null}
        </div>

        <div className="px-5 sm:px-6">
          <TypingIndicator channelId={id} selfId={me} nameOf={(uid) => profiles[uid]?.displayName} />
        </div>
        <DMComposer channelId={id} placeholder={t("social.composerPlaceholder", { name: peerName })} denied={denied} onSend={send} />
      </div>

      {threadRoot ? (
        <DMThreadPanel
          key={threadRoot.id}
          channelId={id}
          root={threadRoot}
          me={me}
          profiles={profiles}
          nameOf={nameOf}
          denied={denied}
          onClose={() => setThreadRootId(null)}
        />
      ) : null}
      {peer ? <UserProfileDialog handle={peer.handle} open={profileOpen} onOpenChange={setProfileOpen} /> : null}
      <MediaLightbox />
    </div>
  );
}

function FriendChip({ userId, relation }: { userId: string; relation: string | undefined }) {
  const t = useT();
  const { request, accept } = useFriendActions();
  if (relation === "FRIENDS") {
    return <span className="hidden rounded-full bg-glitch-success/15 px-2 py-0.5 text-[11px] font-semibold text-glitch-success sm:inline">{t("social.isFriend")}</span>;
  }
  if (relation === "OUTGOING") {
    return <span className="hidden rounded-full bg-glitch-surface-2 px-2 py-0.5 text-[11px] text-glitch-muted sm:inline">{t("social.requestPending")}</span>;
  }
  if (relation === "INCOMING") {
    return (
      <Button type="button" size="sm" className="h-8 gap-1.5 bg-glitch-success text-white hover:bg-glitch-success/90" onClick={() => accept.mutate(userId)}>
        {t("social.accept")}
      </Button>
    );
  }
  if (relation === "NONE") {
    return (
      <Button type="button" size="sm" variant="outline" className="h-8 gap-1.5" onClick={() => request.mutate(userId)} disabled={request.isPending}>
        <UserPlus className="size-3.5" aria-hidden />
        <span className="hidden sm:inline">{t("social.addFriend")}</span>
      </Button>
    );
  }
  return null;
}
