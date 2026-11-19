"use client";

import { useQuery } from "@tanstack/react-query";

import { bffFetch } from "@/lib/bff/client";
import { bffKeys } from "@/lib/bff/query-keys";
import type { ShellDto } from "@/lib/bff/shell-shape";

/**
 * The app shell aggregate: one request per app load (profile, communities
 * with badges, unread count, plan). Kept fresh by realtime events
 * (notification.created/read update it in place), not by polling.
 */
export function useShell(enabled = true) {
  return useQuery({
    queryKey: bffKeys.shell,
    queryFn: ({ signal }) => bffFetch<ShellDto>("/api/bff/shell", { signal }),
    enabled,
    staleTime: 5 * 60_000,
    gcTime: 30 * 60_000,
    retry: 1,
    refetchOnWindowFocus: false,
  });
}
