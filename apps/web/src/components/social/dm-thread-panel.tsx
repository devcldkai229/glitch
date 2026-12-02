"use client";

import { useQuery, useQueryClient } from "@tanstack/react-query";
import { Loader2, MessagesSquare, X } from "lucide-react";
import { useLayoutEffect, useRef, useState } from "react";
import { toast } from "sonner";

import { DMComposer, type ComposerSend } from "@/components/social/dm-composer";
import { DMMessageRow, PendingRow, sameEmoji, toggleReaction, type Pending } from "@/components/social/dm-message";
import { Button } from "@/components/ui/button";
import { dmDeniedText } from "@/hooks/social/use-social";
import { useT } from "@/i18n/provider";
import { MessagingError, messagingErrorText } from "@/lib/messaging/errors";
import { messagingApi, newClientMessageId } from "@/lib/messaging/live-client";
import { messagingQueryKeys } from "@/lib/messaging/query-keys";
import type { MessageWire, ProfilesWire, ThreadRepliesWire } from "@/lib/messaging/wire";
import { startsGroup } from "@/lib/social/types";
import { useRealtimeState } from "@/providers/realtime-provider";

/**
 * A thread inside a DM: the root message, its replies, and a composer. The
 * thread is created on the first reply, so opening an empty one costs nothing.
 * Replies arrive live (thread events on the user stream invalidate the key).
 */
export function DMThreadPanel({
  channelId,
  root,
  me,
  profiles,
  nameOf,
  denied,
  onClose,
}: {
  channelId: string;
  root: MessageWire;
  me: string;
  profiles: ProfilesWire;
  nameOf: (userId: string | null) => string;
  denied: string | null;
  onClose: () => void;
}) {
  const t = useT();
  const qc = useQueryClient();
  const rt = useRealtimeState();
  // The root carries its thread once anyone created it (history refreshes live);
  // createdId covers the moment between our create and that refresh.
  const [createdId, setCreatedId] = useState<string | null>(null);
  const threadId = root.thread?.id ?? createdId;
  const [pending, setPending] = useState<Pending[]>([]);
  const scroller = useRef<HTMLDivElement>(null);
  const replies = useQuery({
    queryKey: messagingQueryKeys.thread(threadId ?? ""),
    queryFn: () => messagingApi.threadReplies(threadId!),
    enabled: Boolean(threadId),
    refetchInterval: rt === "open" ? false : 30_000,
    staleTime: 30_000,
  });
  const items = replies.data?.items ?? [];
  const names: ProfilesWire = { ...profiles, ...(replies.data?.profiles ?? {}) };

  useLayoutEffect(() => {
    const el = scroller.current;
    if (el) el.scrollTop = el.scrollHeight;
  }, [items.length, pending.length]);

  async function deliver(p: Pending) {
    setPending((l) => l.map((x) => (x.clientId === p.clientId ? { ...x, state: "sending" } : x)));
    try {
      let tid = threadId;
      if (!tid) {
        const th = await messagingApi.createThread(channelId, root.id);
        tid = th.id;
        setCreatedId(tid);
      }
      const res = await messagingApi.replyInThread(tid, {
        client_message_id: p.clientId,
        body: p.body,
        ...(p.stickerId ? { sticker_id: p.stickerId } : {}),
        ...(p.attachmentIds?.length ? { attachment_ids: p.attachmentIds } : {}),
      });
      qc.setQueryData<ThreadRepliesWire>(messagingQueryKeys.thread(tid), (d) =>
        d && !d.items.some((i) => i.id === res.id) ? { ...d, items: [...d.items, res] } : d,
      );
      setPending((l) => l.filter((x) => x.clientId !== p.clientId));
      void qc.invalidateQueries({ queryKey: messagingQueryKeys.thread(tid) });
      void qc.invalidateQueries({ queryKey: messagingQueryKeys.history(channelId) });
    } catch (err) {
      setPending((l) => l.map((x) => (x.clientId === p.clientId ? { ...x, state: "failed" } : x)));
      const code = err instanceof MessagingError ? err.code : "";
      toast.error(code.startsWith("DM_") ? (dmDeniedText(t, code.slice(3)) ?? t("social.errGeneric")) : messagingErrorText(err));
    }
  }

  function send(s: ComposerSend) {
    const p: Pending = {
      clientId: newClientMessageId(), body: s.body, sticker: s.sticker, stickerId: s.sticker?.id,
      attachmentIds: s.attachmentIds, fileNames: s.fileNames, state: "sending",
    };
    setPending((l) => [...l, p]);
    void deliver(p);
  }

  async function react(m: MessageWire, emoji: string) {
    const mine = m.reactions.find((r) => sameEmoji(r.emoji, emoji))?.me ?? false;
    if (threadId) {
      qc.setQueryData<ThreadRepliesWire>(messagingQueryKeys.thread(threadId), (d) =>
        d ? { ...d, items: d.items.map((i) => (i.id === m.id ? toggleReaction(i, emoji) : i)) } : d,
      );
    }
    try {
      await messagingApi.react(channelId, m.id, emoji, !mine);
    } catch (err) {
      toast.error(messagingErrorText(err));
    } finally {
      if (threadId) void qc.invalidateQueries({ queryKey: messagingQueryKeys.thread(threadId) });
    }
  }

  async function remove(m: MessageWire) {
    if (!window.confirm(t("social.deleteConfirm"))) return;
    try {
      await messagingApi.remove(channelId, m.id);
    } catch (err) {
      toast.error(messagingErrorText(err));
    } finally {
      if (threadId) void qc.invalidateQueries({ queryKey: messagingQueryKeys.thread(threadId) });
    }
  }

  return (
    <aside
      className="fixed inset-0 z-40 flex flex-col bg-glitch-bg md:static md:z-auto md:w-[380px] md:shrink-0 md:border-l md:border-glitch-border/70 lg:w-[420px]"
      aria-label={t("social.threadTitle")}
    >
      <header className="flex h-14 shrink-0 items-center gap-2 border-b border-glitch-border/70 px-4">
        <MessagesSquare className="size-4 text-glitch-muted" aria-hidden />
        <h2 className="flex-1 font-display text-sm font-semibold text-glitch-text">{t("social.threadTitle")}</h2>
        <Button type="button" variant="ghost" size="icon-sm" onClick={onClose} aria-label={t("social.closeThread")} title={t("social.closeThread")}>
          <X />
        </Button>
      </header>
      <div ref={scroller} className="min-h-0 flex-1 overflow-y-auto pb-2">
        <div className="border-b border-glitch-border/50 pb-2">
          <DMMessageRow
            m={root}
            head
            mine={root.author_id === me}
            name={nameOf(root.author_id)}
            seed={names[root.author_id ?? ""]?.avatarSeed}
            onReact={() => {}}
            onDelete={() => {}}
          />
        </div>
        <p className="px-4 pt-3 text-[11px] font-semibold tracking-wide text-glitch-muted uppercase sm:px-5">
          {items.length === 1 ? t("social.oneReply") : t("social.replies", { n: items.length })}
        </p>
        {threadId && replies.isPending ? (
          <div className="flex items-center justify-center gap-2 py-8 text-sm text-glitch-muted" role="status">
            <Loader2 className="size-4 motion-safe:animate-spin" aria-hidden />
            {t("social.loadingMessages")}
          </div>
        ) : replies.isError ? (
          <div className="py-6 text-center">
            <Button type="button" size="sm" variant="outline" onClick={() => void replies.refetch()}>
              {t("common.retry")}
            </Button>
          </div>
        ) : items.length === 0 && pending.length === 0 ? (
          <p className="px-4 py-6 text-center text-sm text-glitch-muted sm:px-5">{t("social.threadEmpty")}</p>
        ) : null}
        <ol>
          {items.map((m, i) => (
            <li key={m.id}>
              <DMMessageRow
                m={m}
                head={startsGroup(
                  i > 0 ? { authorId: items[i - 1].author_id ?? "", createdAt: items[i - 1].created_at } : undefined,
                  { authorId: m.author_id ?? "", createdAt: m.created_at },
                )}
                mine={m.author_id === me}
                name={nameOf(m.author_id)}
                seed={names[m.author_id ?? ""]?.avatarSeed}
                onReact={(e) => void react(m, e)}
                onDelete={() => void remove(m)}
              />
            </li>
          ))}
          {pending.map((p, i) => (
            <li key={p.clientId}>
              <PendingRow
                p={p}
                head={i === 0 && (items.length === 0 || items[items.length - 1].author_id !== me)}
                name={nameOf(me)}
                seed={names[me]?.avatarSeed}
                onRetry={() => void deliver(p)}
              />
            </li>
          ))}
        </ol>
      </div>
      <DMComposer
        channelId={channelId}
        placeholder={t("social.threadPlaceholder")}
        denied={denied}
        stickers={false}
        compact
        onSend={send}
      />
    </aside>
  );
}
