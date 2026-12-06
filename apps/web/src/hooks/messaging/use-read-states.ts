"use client";

import { useQuery } from "@tanstack/react-query";

import { messagingApi, type ReadStateWire } from "@/lib/messaging/live-client";
import { isMessagingLive } from "@/lib/messaging/messaging-data-source";

const EMPTY: Record<string, ReadStateWire> = {};

/**
 * Unread counters for a set of channels (Messaging #22), keyed by channel id.
 * Realtime invalidates ["messaging", "read-states"] on new messages and read
 * cursor moves, so the list stays fresh without polling.
 */
export function useReadStates(channelIds: string[]): Record<string, ReadStateWire> {
  const ids = [...new Set(channelIds)].sort().slice(0, 100);
  const q = useQuery({
    queryKey: ["messaging", "read-states", ids.join(",")],
    queryFn: async () => {
      const { items } = await messagingApi.readStates(ids);
      return Object.fromEntries(items.map((it) => [it.channel_id, it]));
    },
    enabled: isMessagingLive() && ids.length > 0,
    staleTime: 30_000,
  });
  return q.data ?? EMPTY;
}
