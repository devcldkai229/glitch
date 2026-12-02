"use client";

import { MessagesSquare, Pin, PinOff, RotateCcw, Trash2 } from "lucide-react";
import { useMemo } from "react";

import { UserAvatar } from "@/components/common/user-avatar";
import { MessageAttachments } from "@/components/community/workspace/message-attachments";
import { MessageSticker } from "@/components/community/workspace/message-sticker";
import { RichMessageContent } from "@/components/community/workspace/rich-message-content";
import { MessageTranslateButtons, MessageTranslation } from "@/components/interpreter/message-translate";
import { useFormat, useT } from "@/i18n/provider";
import { emojiFromKey, wireToSampleMessage } from "@/lib/messaging/live-mappers";
import type { MessageWire } from "@/lib/messaging/wire";
import type { toMessageSticker } from "@/lib/stickers/stickers";
import { cn } from "@/lib/utils";

export const QUICK_REACTIONS = ["👍", "❤️", "😂", "😮", "😢", "🔥"];
export const TIME: Intl.DateTimeFormatOptions = { hour: "numeric", minute: "2-digit" };

/** Reaction keys come back as "u:<emoji>" without the U+FE0F presentation selector. */
export const bareEmoji = (e: string) => emojiFromKey(e).replaceAll("️", "");
export const sameEmoji = (key: string, emoji: string) => bareEmoji(key) === bareEmoji(emoji);

/** Toggle one reaction on a cached message (optimistic). */
export function toggleReaction(m: MessageWire, emoji: string): MessageWire {
  const mine = m.reactions.find((r) => sameEmoji(r.emoji, emoji))?.me ?? false;
  const has = m.reactions.some((r) => sameEmoji(r.emoji, emoji));
  const reactions = has
    ? m.reactions
        .map((r) => (sameEmoji(r.emoji, emoji) ? { ...r, me: !mine, count: r.count + (mine ? -1 : 1) } : r))
        .filter((r) => r.count > 0)
    : [...m.reactions, { emoji: `u:${bareEmoji(emoji)}`, count: 1, me: true }];
  return { ...m, reactions };
}

export type Pending = {
  clientId: string;
  body: string;
  stickerId?: string;
  sticker?: ReturnType<typeof toMessageSticker>;
  attachmentIds?: string[];
  fileNames?: string[];
  state: "sending" | "failed";
};

export function ConversationStart({ name, seed, handle, friends }: { name: string; seed?: string | null; handle?: string; friends: boolean }) {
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

export function DayDivider({ iso }: { iso: string }) {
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

export function UnreadDivider() {
  const t = useT();
  return (
    <div className="my-2 flex items-center gap-2 px-4 sm:px-6" role="separator" aria-label={t("social.newMessages")}>
      <span className="h-px flex-1 bg-glitch-danger/70" />
      <span className="rounded bg-glitch-danger px-1.5 text-[10px] font-bold text-white uppercase">{t("social.newMessages")}</span>
    </div>
  );
}

function ToolButton({ label, onClick, danger, children }: { label: string; onClick: () => void; danger?: boolean; children: React.ReactNode }) {
  return (
    <button
      type="button"
      onClick={onClick}
      className={cn(
        "grid size-7 place-items-center rounded-md text-glitch-muted",
        danger ? "hover:bg-glitch-danger/15 hover:text-glitch-danger" : "hover:bg-glitch-surface-2 hover:text-glitch-text",
      )}
      aria-label={label}
      title={label}
    >
      {children}
    </button>
  );
}

/**
 * One DM message. Hover (or focus) shows quick reactions, reply-in-thread,
 * pin and delete (own messages). The thread summary opens the thread panel.
 */
export function DMMessageRow({
  m,
  head,
  mine,
  name,
  seed,
  onReact,
  onDelete,
  onPin,
  onThread,
  highlighted,
}: {
  m: MessageWire;
  head: boolean;
  mine: boolean;
  name: string;
  seed?: string | null;
  onReact: (emoji: string) => void;
  onDelete: () => void;
  onPin?: () => void;
  onThread?: () => void;
  highlighted?: boolean;
}) {
  const t = useT();
  const fmt = useFormat();
  const sample = useMemo(() => wireToSampleMessage(m), [m]);
  const deleted = m.deleted;
  const time = fmt.date(m.created_at, TIME);
  const fullTime = fmt.dateTime(m.created_at);
  const replies = m.thread?.reply_count ?? 0;
  return (
    <article
      id={`msg-${m.id}`}
      className={cn(
        "group relative grid grid-cols-[40px_minmax(0,1fr)] gap-x-3 px-4 hover:bg-glitch-surface/40 sm:px-5",
        head ? "mt-3 pt-1 pb-0.5" : "py-px",
        m.pinned && !deleted && "bg-glitch-accent/[0.04]",
        highlighted && "bg-glitch-accent/10 ring-1 ring-glitch-accent/40",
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
          {m.pinned && !deleted ? (
            <span className="inline-flex items-center gap-0.5 text-[11px] text-glitch-accent">
              <Pin className="size-3" aria-hidden />
              {t("social.pinned")}
            </span>
          ) : null}
        </p>
      ) : null}
      <div className={cn("col-start-2 min-w-0", head ? "" : "row-start-1")}>
        {deleted ? (
          <p className="text-sm text-glitch-muted italic">{t("social.deletedPreview")}</p>
        ) : (
          <>
            {!head && m.pinned ? <Pin className="float-right mt-1 size-3 text-glitch-accent" aria-label={t("social.pinned")} /> : null}
            {m.body ? (
              <div className="text-[15px] leading-relaxed text-glitch-text/95 [overflow-wrap:anywhere]">
                <RichMessageContent
                  message={sample}
                  trailing={m.edited_at ? <span className="ml-1 text-[11px] text-glitch-muted">{t("social.edited")}</span> : null}
                />
                <MessageTranslation channelId={m.channel_id} messageId={m.id} body={m.body} editedAt={m.edited_at} />
              </div>
            ) : null}
            {sample.sticker ? <MessageSticker sticker={sample.sticker} /> : null}
            {sample.attachments.length > 0 ? <MessageAttachments attachments={sample.attachments} /> : null}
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
            {replies > 0 && onThread ? (
              <button
                type="button"
                onClick={onThread}
                className="mt-1 inline-flex items-center gap-1.5 rounded-md px-1.5 py-0.5 text-[13px] font-semibold text-glitch-accent hover:bg-glitch-accent/10"
              >
                <MessagesSquare className="size-3.5" aria-hidden />
                {replies === 1 ? t("social.oneReply") : t("social.replies", { n: replies })}
              </button>
            ) : null}
          </>
        )}
      </div>
      {!deleted ? (
        <div className="absolute -top-3 right-4 hidden items-center gap-0.5 rounded-lg border border-glitch-border/70 bg-glitch-surface p-0.5 shadow-md group-focus-within:flex group-hover:flex">
          {QUICK_REACTIONS.map((e) => (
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
          {m.body ? (
            <MessageTranslateButtons channelId={m.channel_id} messageId={m.id} body={m.body} editedAt={m.edited_at} />
          ) : null}
          {onThread ? (
            <ToolButton label={t("social.openThread")} onClick={onThread}>
              <MessagesSquare className="size-3.5" />
            </ToolButton>
          ) : null}
          {onPin ? (
            <ToolButton label={m.pinned ? t("social.unpin") : t("social.pin")} onClick={onPin}>
              {m.pinned ? <PinOff className="size-3.5" /> : <Pin className="size-3.5" />}
            </ToolButton>
          ) : null}
          {mine ? (
            <ToolButton label={t("social.deleteMessage")} onClick={onDelete} danger>
              <Trash2 className="size-3.5" />
            </ToolButton>
          ) : null}
        </div>
      ) : null}
    </article>
  );
}

export function PendingRow({ p, head, name, seed, onRetry }: { p: Pending; head: boolean; name: string; seed?: string | null; onRetry: () => void }) {
  const t = useT();
  return (
    <article className={cn("grid grid-cols-[40px_minmax(0,1fr)] gap-x-3 px-4 sm:px-5", head ? "mt-3 pt-1" : "py-px", p.state === "sending" && "opacity-70")}>
      <div>{head ? <UserAvatar name={name} dicebearSeed={seed} size="md" /> : null}</div>
      <div className="min-w-0">
        {head ? <p className="text-[15px] font-semibold text-glitch-accent">{name}</p> : null}
        {p.body ? <p className="text-[15px] leading-relaxed whitespace-pre-wrap text-glitch-text/95 [overflow-wrap:anywhere]">{p.body}</p> : null}
        {p.sticker ? <MessageSticker sticker={p.sticker} /> : null}
        {p.fileNames?.length ? (
          <ul className="mt-1 flex flex-wrap gap-1.5">
            {p.fileNames.map((n, i) => (
              <li key={`${n}-${i}`} className="rounded-md bg-glitch-surface-2 px-2 py-1 text-[12px] text-glitch-muted">
                {n}
              </li>
            ))}
          </ul>
        ) : null}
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
