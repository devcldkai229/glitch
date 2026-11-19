"use client";

import { useQuery } from "@tanstack/react-query";

/** Online state per user id (undefined = unknown). Refreshed every 30s while shown. */
export function usePresence(userIds: string[]): Record<string, boolean | undefined> {
  const ids = [...new Set(userIds)].sort().slice(0, 100);
  const q = useQuery({
    queryKey: ["realtime", "presence", ids.join(",")],
    queryFn: async () => {
      const res = await fetch("/api/realtime/presence", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        credentials: "same-origin",
        body: JSON.stringify({ user_ids: ids }),
      });
      if (!res.ok) throw new Error(`presence ${res.status}`);
      const body = (await res.json()) as { items: Array<{ user_id: string; online: boolean | null }> };
      return Object.fromEntries(body.items.map((i) => [i.user_id, i.online ?? undefined]));
    },
    enabled: ids.length > 0,
    staleTime: 25_000,
    refetchInterval: 30_000,
    refetchIntervalInBackground: false,
  });
  return (q.data ?? {}) as Record<string, boolean | undefined>;
}
