/**
 * Message grouping / date helpers for Workspace V2 (presentation only).
 * Locale/timeZone fixed so SSR and client hydrate identically.
 */

import type { SampleMessage } from "@/data/community/types";

const GROUP_MS = 5 * 60 * 1000;
const LOCALE = "en-US";
const TZ = "UTC";

export type MessageListItem =
  | { kind: "date"; id: string; label: string; dateKey: string }
  | { kind: "unread"; id: string }
  | { kind: "message"; message: SampleMessage; showHeader: boolean };

function dateKey(iso: string): string {
  return iso.slice(0, 10);
}

function utcDateKey(d: Date): string {
  return d.toISOString().slice(0, 10);
}

function dateLabel(iso: string): string {
  const key = dateKey(iso);
  const now = new Date();
  const todayKey = utcDateKey(now);
  const yday = new Date(now);
  yday.setUTCDate(yday.getUTCDate() - 1);
  if (key === todayKey) return "Today";
  if (key === utcDateKey(yday)) return "Yesterday";
  return new Date(iso).toLocaleDateString(LOCALE, {
    weekday: "short",
    month: "short",
    day: "numeric",
    year: "numeric",
    timeZone: TZ,
  });
}

/** Sort ascending (oldest first) for chat timelines — prefer channel_seq. */
export function sortMessagesAsc(messages: SampleMessage[]): SampleMessage[] {
  return [...messages].sort((a, b) => {
    const sa = a.seq ?? 0;
    const sb = b.seq ?? 0;
    if (sa !== sb && sa > 0 && sb > 0) return sa - sb;
    if (sa !== sb && (sa > 0 || sb > 0)) return sa - sb;
    return (
      new Date(a.createdAt).getTime() - new Date(b.createdAt).getTime()
    );
  });
}

export function buildMessageListItems(
  messages: SampleMessage[],
): MessageListItem[] {
  const sorted = sortMessagesAsc(messages);
  const items: MessageListItem[] = [];
  let lastAuthor: string | null = null;
  let lastTs = 0;
  let lastDate: string | null = null;

  for (const message of sorted) {
    const key = dateKey(message.createdAt);
    if (key !== lastDate) {
      items.push({
        kind: "date",
        id: `date-${key}`,
        label: dateLabel(message.createdAt),
        dateKey: key,
      });
      lastDate = key;
      lastAuthor = null;
      lastTs = 0;
    }
    if (message.isUnreadBoundary) {
      items.push({ kind: "unread", id: `unread-${message.id}` });
      lastAuthor = null;
      lastTs = 0;
    }
    const ts = new Date(message.createdAt).getTime();
    const showHeader =
      message.authorId !== lastAuthor || ts - lastTs > GROUP_MS;
    items.push({ kind: "message", message, showHeader });
    lastAuthor = message.authorId;
    lastTs = ts;
  }
  return items;
}

/**
 * Clock time in the viewer's own time zone (Asia/Ho_Chi_Minh for most users),
 * matching the message list. Only rendered client-side after data loads, so
 * there is no server/client hydration mismatch to guard against.
 */
export function formatMessageTime(iso: string): string {
  return new Date(iso).toLocaleTimeString(LOCALE, {
    hour: "numeric",
    minute: "2-digit",
  });
}

/** Message id at unread boundary, or null if none. */
export function findUnreadBoundaryMessageId(
  messages: SampleMessage[],
): string | null {
  const boundary = sortMessagesAsc(messages).find((m) => m.isUnreadBoundary);
  return boundary?.id ?? null;
}
