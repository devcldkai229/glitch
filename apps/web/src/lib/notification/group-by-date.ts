import type { SampleNotification } from "@/data/notification/types";

export type NotificationDateGroup = {
  id: string;
  label: string;
  items: SampleNotification[];
};

const LOCALE = "en-US";
const TZ = "UTC";
/** Aligned with notification fixtures — stable for SSR/prerender. */
export const NOTIFICATION_FIXTURE_NOW = new Date("2026-11-03T06:00:00.000Z");

function dayKey(iso: string): string {
  return iso.slice(0, 10);
}

function labelFor(iso: string, now: Date): string {
  const key = dayKey(iso);
  const today = now.toISOString().slice(0, 10);
  const yday = new Date(now);
  yday.setUTCDate(yday.getUTCDate() - 1);
  const yKey = yday.toISOString().slice(0, 10);
  if (key === today) return "Today";
  if (key === yKey) return "Yesterday";
  return "Earlier";
}

export function groupNotificationsByDate(
  items: SampleNotification[],
  now: Date = NOTIFICATION_FIXTURE_NOW,
): NotificationDateGroup[] {
  const order: string[] = [];
  const map = new Map<string, SampleNotification[]>();
  for (const n of items) {
    const label = labelFor(n.createdAt, now);
    if (!map.has(label)) {
      map.set(label, []);
      order.push(label);
    }
    map.get(label)!.push(n);
  }
  return order.map((label) => ({
    id: label.toLowerCase(),
    label,
    items: map.get(label)!,
  }));
}

export function formatRelativeTime(
  iso: string,
  now: Date = NOTIFICATION_FIXTURE_NOW,
): string {
  const diff = now.getTime() - new Date(iso).getTime();
  const mins = Math.floor(diff / 60_000);
  if (mins < 1) return "Just now";
  if (mins < 60) return `${mins}m`;
  const hours = Math.floor(mins / 60);
  if (hours < 24) return `${hours}h`;
  const days = Math.floor(hours / 24);
  if (days < 7) return `${days}d`;
  return new Date(iso).toLocaleDateString(LOCALE, {
    month: "short",
    day: "numeric",
    timeZone: TZ,
  });
}
