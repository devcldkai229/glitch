"use client";

import { useInfiniteQuery, useMutation, useQueryClient, type InfiniteData } from "@tanstack/react-query";
import { useMemo } from "react";

import { useShell } from "@/hooks/bff/use-shell";
import { bffFetch } from "@/lib/bff/client";
import { bffKeys } from "@/lib/bff/query-keys";
import type { ShellDto } from "@/lib/bff/shell-shape";
import { toLive, type LiveNotification, type NotificationPageWire } from "@/lib/notification/live";

type Filter = "all" | "unread";

/**
 * The inbox, page by page (keyset cursor). Refreshed by realtime
 * notification.created/read invalidations; no polling.
 */
export function useLiveNotifications(filter: Filter, opts: { limit?: number; enabled?: boolean } = {}) {
  const shell = useShell();
  const q = useInfiniteQuery({
    queryKey: [...bffKeys.notifications(filter), opts.limit ?? 20],
    queryFn: ({ pageParam, signal }) =>
      bffFetch<NotificationPageWire>(
        `/api/bff/notifications?filter=${filter}&limit=${opts.limit ?? 20}${pageParam ? `&cursor=${encodeURIComponent(pageParam)}` : ""}`,
        { signal },
      ),
    initialPageParam: "",
    getNextPageParam: (last) => last.next_cursor ?? undefined,
    enabled: opts.enabled ?? true,
    staleTime: 60_000,
  });
  const names = useMemo(() => {
    const out: Record<string, string> = {};
    for (const c of shell.data?.communities ?? []) out[c.id] = c.name;
    return out;
  }, [shell.data?.communities]);
  const items = useMemo<LiveNotification[]>(
    () => (q.data?.pages ?? []).flatMap((p) => p.items.map((w) => toLive(w, p.profiles ?? {}, names))),
    [q.data, names],
  );
  return { ...q, items, unread: shell.data?.notifications?.unread ?? 0, capped: shell.data?.notifications?.capped ?? false };
}

function patchRead(qc: ReturnType<typeof useQueryClient>, ids: Set<string> | "all") {
  qc.setQueriesData<InfiniteData<NotificationPageWire>>({ queryKey: ["notification", "list"] }, (data) =>
    data
      ? {
          ...data,
          pages: data.pages.map((p) => ({
            ...p,
            items: p.items.map((i) => (ids === "all" || ids.has(i.id) ? { ...i, read: true } : i)),
          })),
        }
      : data,
  );
}

function patchUnread(qc: ReturnType<typeof useQueryClient>, delta: number | "zero") {
  qc.setQueryData<ShellDto>(bffKeys.shell, (s) =>
    s?.notifications
      ? { ...s, notifications: { ...s.notifications, unread: delta === "zero" ? 0 : Math.max(0, s.notifications.unread + delta) } }
      : s,
  );
}

/** Mark read / mark all / hide with optimistic badge and list updates. */
export function useNotificationActions() {
  const qc = useQueryClient();
  const settle = () => {
    void qc.invalidateQueries({ queryKey: ["notification", "list"] });
    void qc.invalidateQueries({ queryKey: bffKeys.shell });
  };
  const markRead = useMutation({
    mutationFn: (id: string) => bffFetch(`/api/gw/notification/v1/notifications/${id}/read`, { method: "POST" }),
    onMutate: (id) => {
      patchRead(qc, new Set([id]));
      patchUnread(qc, -1);
    },
    onError: settle,
  });
  const markAll = useMutation({
    mutationFn: (communityId?: string) =>
      bffFetch(`/api/gw/notification/v1/notifications/read`, { method: "POST", body: communityId ? { community_id: communityId } : {} }),
    onMutate: (communityId) => {
      if (!communityId) {
        patchRead(qc, "all");
        patchUnread(qc, "zero");
      }
    },
    onSettled: settle,
  });
  const hide = useMutation({
    mutationFn: (id: string) => bffFetch(`/api/gw/notification/v1/notifications/${id}`, { method: "DELETE" }),
    onMutate: (id) => {
      qc.setQueriesData<InfiniteData<NotificationPageWire>>({ queryKey: ["notification", "list"] }, (data) =>
        data ? { ...data, pages: data.pages.map((p) => ({ ...p, items: p.items.filter((i) => i.id !== id) })) } : data,
      );
    },
    onSettled: settle,
  });
  return { markRead, markAll, hide };
}

export type NotificationTarget = {
  community_id: string | null;
  channel_id: string | null;
  message_id: string | null;
  seq: number | null;
  thread_id: string | null;
};

/** #7: ACL is rechecked by the service; 404 means the target is gone or no longer visible. */
export function fetchTarget(id: string) {
  return bffFetch<NotificationTarget>(`/api/gw/notification/v1/notifications/${id}/target`);
}
