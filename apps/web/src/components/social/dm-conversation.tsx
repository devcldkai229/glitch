"use client";

import { useInfiniteQuery, useQueryClient, type InfiniteData } from "@tanstack/react-query";
import { useReducedMotion } from "motion/react";
import { ArrowDown, ArrowLeft, Loader2, RotateCcw, SendHorizontal, Smile, Sticker, Trash2, UserPlus, UserRound } from "lucide-react";
import Link from "next/link";
import { useSession } from "next-auth/react";
import { useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState } from "react";
import { toast } from "sonner";

import { UserAvatar } from "@/components/common/user-avatar";
import { MessageSticker } from "@/components/community/workspace/message-sticker";
import { RichMessageContent } from "@/components/community/workspace/rich-message-content";
import { StickerPicker } from "@/components/community/workspace/sticker-picker";
import { UserProfileDialog } from "@/components/profile/user-profile-card";
import { Button } from "@/components/ui/button";
import { dmDeniedText, useDM, useFriendActions, useFriendRelation } from "@/hooks/social/use-social";
import { usePresence } from "@/hooks/use-presence";
import { useFormat, useT } from "@/i18n/provider";
import { REACTION_EMOJI_PICKER } from "@/lib/community/messaging-connection";
import { MessagingError, messagingErrorText } from "@/lib/messaging/errors";
import { messagingApi, newClientMessageId } from "@/lib/messaging/live-client";
import { emojiFromKey, wireToSampleMessage } from "@/lib/messaging/live-mappers";
import { messagingQueryKeys } from "@/lib/messaging/query-keys";
import type { HistoryWire, MessageWire, ProfilesWire } from "@/lib/messaging/wire";
import { socialKeys } from "@/lib/social/client";
import { newDay, startsGroup, type DMPageWire } from "@/lib/social/types";
import { toMessageSticker } from "@/lib/stickers/stickers";
import { useRealtimeState } from "@/providers/realtime-provider";
import { cn } from "@/lib/utils";

const PAGE = 50;
const QUICK = ["👍", "❤️", "😂", "😮", "😢", "🔥"];
/** Reaction keys come back as "u:<emoji>" without the U+FE0F presentation selector. */
const bareEmoji = (e: string) => emojiFromKey(e).replaceAll("\uFE0F", "");
const sameEmoji = (key: string, emoji: string) => bareEmoji(key) === bareEmoji(emoji);

const TIME: Intl.DateTimeFormatOptions = { hour: "numeric", minute: "2-digit" };

type Pending = {
  clientId: string;
  body: string;
  stickerId?: string;
  sticker?: ReturnType<typeof toMessageSticker>;
  state: "sending" | "failed";
  at: string;
};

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
  const fmt = useFormat();
  const qc = useQueryClient();
  const reduced = useReducedMotion();
  const { data: session } = useSession();
  const me = session?.userId ?? "";
  const dm = useDM(id);
  const history = useDMHistory(id);
  const peerId = dm.data?.peer_user_id;
  const relation = useFriendRelation(peerId);
  const presence = usePresence(peerId ? [peerId] : []);
  const [pending, setPending] = useState<Pending[]>([]);
  const [profileOpen, setProfileOpen] = useState(false);
  const scroller = useRef<HTMLDivElement>(null);
  const atBottom = useRef(true);
  const [showJump, setShowJump] = useState(false);
  const restore = useRef<{ height: number; top: number } | null>(null);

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
  const canSend = dm.data?.can_send;
  const denied = dmDeniedText(t, canSend);
  const newestSeq = messages.length ? messages[messages.length - 1].seq : 0;
  // Fixed when the view mounts: the "New" divider does not jump while reading.
  const [unreadSeq] = useState(initialUnreadSeq);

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
    const el = scroller.current;
    if (!el) return;
    el.scrollTo({ top: el.scrollHeight, behavior: reduced ? "auto" : "smooth" });
  }

  /** Append the server's copy to the newest page (dedup by id) so it never flickers. */
  function addToHistory(m: MessageWire, extra?: ProfilesWire) {
    qc.setQueryData<InfiniteData<HistoryWire>>([...messagingQueryKeys.history(id), "dm"], (data) => {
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

  function send(body: string, sticker?: Pending["sticker"]) {
    const p: Pending = {
      clientId: newClientMessageId(),
      body,
      stickerId: sticker?.id,
      sticker,
      state: "sending",
      at: new Date().toISOString(),
    };
    atBottom.current = true;
    setPending((list) => [...list, p]);
    void deliver(p);
  }

  async function react(m: MessageWire, emoji: string) {
    const mine = m.reactions.find((r) => sameEmoji(r.emoji, emoji))?.me ?? false;
    // Optimistic toggle on the cached message.
    qc.setQueryData<InfiniteData<HistoryWire>>([...messagingQueryKeys.history(id), "dm"], (data) =>
      data
        ? {
            ...data,
            pages: data.pages.map((p) => ({
              ...p,
              items: p.items.map((i) => {
                if (i.id !== m.id) return i;
                const has = i.reactions.find((r) => sameEmoji(r.emoji, emoji));
                const reactions = has
                  ? i.reactions
                      .map((r) => (sameEmoji(r.emoji, emoji) ? { ...r, me: !mine, count: r.count + (mine ? -1 : 1) } : r))
                      .filter((r) => r.count > 0)
                  : [...i.reactions, { emoji: `u:${bareEmoji(emoji)}`, count: 1, me: true }];
                return { ...i, reactions };
              }),
            })),
          }
        : data,
    );
    try {
      await messagingApi.react(id, m.id, emoji, !mine);
    } catch (err) {
      toast.error(messagingErrorText(err));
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
    <div className="flex min-h-0 flex-1 flex-col">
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
          {history.isPending || dm.isPending ? (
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
                  const cur = { authorId: m.author_id ?? "", createdAt: m.created_at };
                  const day = newDay(prev?.created_at, m.created_at);
                  const head = day || startsGroup(prev ? { authorId: prev.author_id ?? "", createdAt: prev.created_at } : undefined, cur);
                  return (
                    <li key={m.id}>
                      {day ? <DayDivider iso={m.created_at} /> : null}
                      {unreadSeq > 0 && m.seq === unreadSeq && m.author_id !== me ? <UnreadDivider /> : null}
                      <MessageRow
                        m={m}
                        head={head}
                        mine={m.author_id === me}
                        name={m.author_id === me ? (profiles[me]?.displayName ?? t("social.you")) : (profiles[m.author_id ?? ""]?.displayName ?? peerName)}
                        seed={profiles[m.author_id ?? ""]?.avatarSeed}
                        time={fmt.date(m.created_at, TIME)}
                        fullTime={fmt.dateTime(m.created_at)}
                        onReact={(e) => void react(m, e)}
                        onDelete={() => void remove(m)}
                      />
                    </li>
                  );
                })}
                {pending.map((p, i) => (
                  <li key={p.clientId}>
                    <PendingRow
                      p={p}
                      head={i === 0 && (messages.length === 0 || messages[messages.length - 1].author_id !== me)}
                      name={profiles[me]?.displayName ?? t("social.you")}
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

      <DMComposer peerName={peerName} denied={denied} onSend={send} disabled={!dm.data} />
      {peer ? <UserProfileDialog handle={peer.handle} open={profileOpen} onOpenChange={setProfileOpen} /> : null}
    </div>
  );
}

function ConversationStart({ name, seed, handle, friends }: { name: string; seed?: string | null; handle?: string; friends: boolean }) {
  const t = useT();
  return (
    <div className="px-4 pt-8 pb-4 sm:px-6">
      <UserAvatar name={name} dicebearSeed={seed} size="xl" />
      <h2 className="mt-3 font-display text-2xl font-semibold text-glitch-text">{name}</h2>
      {handle ? <p className="font-mono text-sm text-glitch-muted">@{handle}</p> : null}
      <p className="mt-2 text-sm text-glitch-muted">
        {t("social.start", { name })} {friends ? t("social.startFriends") : t("social.startStrangers")}
      </p>
    </div>
  );
}

function DayDivider({ iso }: { iso: string }) {
  const t = useT();
  const fmt = useFormat();
  const d = new Date(iso);
  const today = new Date();
  const yesterday = new Date(today);
  yesterday.setDate(today.getDate() - 1);
  const same = (a: Date, b: Date) => a.toDateString() === b.toDateString();
  const label = same(d, today) ? t("social.today") : same(d, yesterday) ? t("social.yesterday") : fmt.date(iso, { weekday: "long", day: "numeric", month: "long", year: "numeric" });
  return (
    <div className="my-4 flex items-center gap-3 px-4 sm:px-6" role="separator" aria-label={label}>
      <span className="h-px flex-1 bg-glitch-border/70" />
      <span className="text-[11px] font-semibold text-glitch-muted">{label}</span>
      <span className="h-px flex-1 bg-glitch-border/70" />
    </div>
  );
}

function UnreadDivider() {
  const t = useT();
  return (
    <div className="my-2 flex items-center gap-2 px-4 sm:px-6" role="separator" aria-label={t("social.newMessages")}>
      <span className="h-px flex-1 bg-glitch-danger/70" />
      <span className="rounded bg-glitch-danger px-1.5 text-[10px] font-bold text-white uppercase">{t("social.newMessages")}</span>
    </div>
  );
}

function MessageRow({
  m,
  head,
  mine,
  name,
  seed,
  time,
  fullTime,
  onReact,
  onDelete,
}: {
  m: MessageWire;
  head: boolean;
  mine: boolean;
  name: string;
  seed?: string | null;
  time: string;
  fullTime: string;
  onReact: (emoji: string) => void;
  onDelete: () => void;
}) {
  const t = useT();
  const sample = useMemo(() => wireToSampleMessage(m), [m]);
  const deleted = m.deleted;
  return (
    <article
      id={`msg-${m.id}`}
      className={cn(
        "group relative grid grid-cols-[40px_minmax(0,1fr)] gap-x-3 px-4 hover:bg-glitch-surface/40 sm:px-5",
        head ? "mt-3 pt-1 pb-0.5" : "py-px",
      )}
    >
      <div className="row-span-2 pt-0.5">
        {head ? (
          <UserAvatar name={name} dicebearSeed={seed} size="md" />
        ) : (
          <time className="invisible block pt-1 text-right text-[10px] text-glitch-muted group-hover:visible" dateTime={m.created_at} title={fullTime}>
            {time}
          </time>
        )}
      </div>
      {head ? (
        <p className="flex items-baseline gap-2">
          <span className={cn("text-[15px] font-semibold", mine ? "text-glitch-accent" : "text-glitch-text")}>{name}</span>
          <time className="text-[11px] text-glitch-muted" dateTime={m.created_at} title={fullTime}>
            {time}
          </time>
        </p>
      ) : null}
      <div className={cn("col-start-2 min-w-0", head ? "" : "row-start-1")}>
        {deleted ? (
          <p className="text-sm text-glitch-muted italic">{t("social.deletedPreview")}</p>
        ) : (
          <>
            {m.body ? (
              <div className="text-[15px] leading-relaxed text-glitch-text/95 [overflow-wrap:anywhere]">
                <RichMessageContent
                  message={sample}
                  trailing={m.edited_at ? <span className="ml-1 text-[11px] text-glitch-muted">{t("social.edited")}</span> : null}
                />
              </div>
            ) : null}
            {sample.sticker ? <MessageSticker sticker={sample.sticker} /> : null}
            {sample.reactions.length > 0 ? (
              <div className="mt-1 flex flex-wrap gap-1">
                {sample.reactions.map((r) => (
                  <button
                    key={r.emoji}
                    type="button"
                    onClick={() => onReact(r.emoji)}
                    aria-pressed={r.me}
                    className={cn(
                      "flex h-6 items-center gap-1 rounded-full border px-2 text-xs transition-colors",
                      r.me ? "border-glitch-accent/60 bg-glitch-accent/15 text-glitch-text" : "border-glitch-border/70 bg-glitch-surface/60 text-glitch-muted hover:border-glitch-border",
                    )}
                  >
                    <span aria-hidden>{r.emoji}</span>
                    <span className="font-semibold tabular-nums">{r.count}</span>
                  </button>
                ))}
              </div>
            ) : null}
          </>
        )}
      </div>
      {!deleted ? (
        <div className="absolute -top-3 right-4 hidden items-center gap-0.5 rounded-lg border border-glitch-border/70 bg-glitch-surface p-0.5 shadow-md group-focus-within:flex group-hover:flex">
          {QUICK.map((e) => (
            <button
              key={e}
              type="button"
              onClick={() => onReact(e)}
              className="grid size-7 place-items-center rounded-md text-base hover:bg-glitch-surface-2"
              aria-label={`${t("social.react")} ${e}`}
            >
              {e}
            </button>
          ))}
          {mine ? (
            <button
              type="button"
              onClick={onDelete}
              className="grid size-7 place-items-center rounded-md text-glitch-muted hover:bg-glitch-danger/15 hover:text-glitch-danger"
              aria-label={t("social.deleteMessage")}
              title={t("social.deleteMessage")}
            >
              <Trash2 className="size-3.5" />
            </button>
          ) : null}
        </div>
      ) : null}
    </article>
  );
}

function PendingRow({ p, head, name, seed, onRetry }: { p: Pending; head: boolean; name: string; seed?: string | null; onRetry: () => void }) {
  const t = useT();
  return (
    <article className={cn("grid grid-cols-[40px_minmax(0,1fr)] gap-x-3 px-4 sm:px-5", head ? "mt-3 pt-1" : "py-px", p.state === "sending" && "opacity-70")}>
      <div>{head ? <UserAvatar name={name} dicebearSeed={seed} size="md" /> : null}</div>
      <div className="min-w-0">
        {head ? <p className="text-[15px] font-semibold text-glitch-accent">{name}</p> : null}
        {p.body ? <p className="text-[15px] leading-relaxed whitespace-pre-wrap text-glitch-text/95 [overflow-wrap:anywhere]">{p.body}</p> : null}
        {p.sticker ? <MessageSticker sticker={p.sticker} /> : null}
        {p.state === "failed" ? (
          <button type="button" onClick={onRetry} className="mt-0.5 flex items-center gap-1 text-[12px] font-semibold text-glitch-danger hover:underline">
            <RotateCcw className="size-3" aria-hidden />
            {t("social.sendFailed")}
          </button>
        ) : (
          <p className="text-[11px] text-glitch-muted" role="status">
            {t("social.sending")}
          </p>
        )}
      </div>
    </article>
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

function DMComposer({
  peerName,
  denied,
  disabled,
  onSend,
}: {
  peerName: string;
  denied: string | null;
  disabled: boolean;
  onSend: (body: string, sticker?: ReturnType<typeof toMessageSticker>) => void;
}) {
  const t = useT();
  const [draft, setDraft] = useState("");
  const [emojiOpen, setEmojiOpen] = useState(false);
  const [stickerOpen, setStickerOpen] = useState(false);
  const ref = useRef<HTMLTextAreaElement>(null);
  const blocked = Boolean(denied) || disabled;

  useLayoutEffect(() => {
    const el = ref.current;
    if (!el) return;
    el.style.height = "auto";
    el.style.height = `${Math.min(el.scrollHeight, 200)}px`;
  }, [draft]);

  function submit() {
    const body = draft.trim();
    if (!body || blocked) return;
    onSend(body);
    setDraft("");
    ref.current?.focus();
  }

  if (denied) {
    return (
      <footer className="shrink-0 px-4 pt-1 pb-4 sm:px-5">
        <p className="rounded-xl border border-glitch-border/70 bg-glitch-surface/50 px-4 py-3 text-center text-sm text-glitch-muted" role="status">
          {denied}
        </p>
      </footer>
    );
  }

  return (
    <footer className="relative shrink-0 px-4 pt-1 pb-4 sm:px-5">
      <div className="flex items-end gap-1 rounded-xl border border-glitch-border/70 bg-glitch-surface/60 px-2 py-1.5 focus-within:border-glitch-accent/50">
        <label className="min-w-0 flex-1">
          <span className="sr-only">{t("social.composerPlaceholder", { name: peerName })}</span>
          <textarea
            ref={ref}
            rows={1}
            value={draft}
            maxLength={4000}
            disabled={blocked}
            onChange={(e) => setDraft(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === "Enter" && !e.shiftKey && !e.nativeEvent.isComposing) {
                e.preventDefault();
                submit();
              }
            }}
            placeholder={t("social.composerPlaceholder", { name: peerName })}
            className="block max-h-[200px] min-h-9 w-full resize-none bg-transparent px-2 py-2 text-[15px] leading-5 text-glitch-text outline-none placeholder:text-glitch-muted"
          />
        </label>
        <div className="relative">
          <Button
            type="button"
            variant="ghost"
            size="sm"
            className="size-9 rounded-lg p-0 text-glitch-muted hover:text-glitch-text"
            aria-label={t("composer.emoji")}
            aria-expanded={emojiOpen}
            onClick={() => {
              setStickerOpen(false);
              setEmojiOpen((o) => !o);
            }}
          >
            <Smile className="size-[18px]" />
          </Button>
          {emojiOpen ? (
            <div className="absolute right-0 bottom-full z-20 mb-2 grid grid-cols-6 gap-0.5 rounded-xl border border-glitch-border/70 bg-glitch-surface p-2 shadow-2xl">
              {REACTION_EMOJI_PICKER.map((em) => (
                <button
                  key={em}
                  type="button"
                  className="rounded-md p-1.5 text-lg hover:bg-glitch-surface-2"
                  onClick={() => {
                    setDraft((d) => d + em);
                    setEmojiOpen(false);
                    ref.current?.focus();
                  }}
                >
                  {em}
                </button>
              ))}
            </div>
          ) : null}
        </div>
        <div className="relative">
          <Button
            type="button"
            variant="ghost"
            size="sm"
            className="size-9 rounded-lg p-0 text-glitch-muted hover:text-glitch-text"
            aria-label={t("stickers.open")}
            aria-expanded={stickerOpen}
            onClick={() => {
              setEmojiOpen(false);
              setStickerOpen((o) => !o);
            }}
          >
            <Sticker className="size-[18px]" />
          </Button>
          {stickerOpen ? (
            <StickerPicker
              onClose={() => {
                setStickerOpen(false);
                ref.current?.focus();
              }}
              onPick={(s, pack) => {
                onSend("", toMessageSticker(s, pack?.name));
                setStickerOpen(false);
              }}
            />
          ) : null}
        </div>
        <Button
          type="button"
          size="sm"
          disabled={blocked || !draft.trim()}
          onClick={submit}
          className="size-9 rounded-lg bg-glitch-accent p-0 text-glitch-bg hover:bg-glitch-accent/90 disabled:bg-glitch-surface-2 disabled:text-glitch-muted"
          aria-label={t("social.send")}
          title={t("social.sendHint")}
        >
          <SendHorizontal className="size-4" aria-hidden />
        </Button>
      </div>
    </footer>
  );
}
