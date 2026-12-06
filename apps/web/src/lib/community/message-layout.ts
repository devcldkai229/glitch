/**
 * Message grouping / date helpers for Workspace V2 (presentation only).
 * Day boundaries, "Today"/"Yesterday" and times follow the account's language
 * and time zone (I18nProvider sets them on <html>). Message lists render only
 * after the client fetched them, so SSR never formats these.
 */

import type { SampleMessage } from "@/data/community/types";
import { INTL_TAG } from "../../i18n/config.ts";
import { currentLocale, currentTimeZone, tNow } from "../../i18n/now.ts";

const GROUP_MS = 5 * 60 * 1000;

export type MessageListItem =
  | { kind: "date"; id: string; label: string; dateKey: string }
  | { kind: "unread"; id: string }
  | { kind: "message"; message: SampleMessage; showHeader: boolean };

/** YYYY-MM-DD of an instant in the account time zone. */
export function zonedDateKey(d: Date | string, timeZone: string = currentTimeZone()): string {
  // en-CA formats dates as YYYY-MM-DD.
  return new Intl.DateTimeFormat("en-CA", { timeZone, year: "numeric", month: "2-digit", day: "2-digit" })
    .format(typeof d === "string" ? new Date(d) : d);
}

function dateKey(iso: string): string {
  return zonedDateKey(iso);
}

function dateLabel(iso: string): string {
  const tz = currentTimeZone();
  const key = zonedDateKey(iso, tz);
  const now = Date.now();
  if (key === zonedDateKey(new Date(now), tz)) return tNow("notif.groups.today");
  if (key === zonedDateKey(new Date(now - 86_400_000), tz)) return tNow("notif.groups.yesterday");
  return new Date(iso).toLocaleDateString(INTL_TAG[currentLocale()], {
    weekday: "short",
    month: "short",
    day: "numeric",
    year: "numeric",
    timeZone: tz,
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
  return new Date(iso).toLocaleTimeString(INTL_TAG[currentLocale()], {
    hour: "numeric",
    minute: "2-digit",
    timeZone: currentTimeZone(),
  });
}

/** Message id at unread boundary, or null if none. */
export function findUnreadBoundaryMessageId(
  messages: SampleMessage[],
): string | null {
  const boundary = sortMessagesAsc(messages).find((m) => m.isUnreadBoundary);
  return boundary?.id ?? null;
}
