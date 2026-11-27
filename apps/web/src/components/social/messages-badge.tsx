"use client";

import { useDMUnread, useFriendSummary } from "@/hooks/social/use-social";
import { badgeLabel } from "@/lib/social/types";

/** Unread conversations + incoming friend requests (both capped, kept live by realtime). */
export function useMessagesBadge(): { count: number; label: string | null } {
  const dms = useDMUnread();
  const friends = useFriendSummary();
  const count = (dms.data?.conversations ?? 0) + (friends.data?.incoming ?? 0);
  return { count, label: count > 0 ? badgeLabel(count) : null };
}

export function MessagesBadge({ label }: { label: string | null }) {
  if (!label) return null;
  return (
    <span
      aria-hidden
      className="absolute -top-0.5 -right-0.5 flex h-4.5 min-w-4.5 items-center justify-center rounded-full bg-glitch-unread px-1 text-[10px] font-bold text-white ring-2 ring-glitch-bg"
    >
      {label}
    </span>
  );
}
