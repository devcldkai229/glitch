"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";

import { bffFetch, BffError } from "@/lib/bff/client";
import type { Broadcast, BroadcastDetail, BroadcastList, LiveDiscover, LiveAudience, LiveOrigin, LiveTicket, PlaybackGrant, StageSeat } from "@/lib/live/types";

const READ = "/api/bff/live";
const GW = "/api/gw/broadcast/v1";

export const liveKeys = {
  all: ["live"] as const,
  list: (scope: string) => ["live", "list", scope] as const,
  one: (id: string) => ["live", "one", id] as const,
};

/** Live now: discoverable ones (scope "broadcasts/live") or one community's. */
export function useLiveList(scope: string | null, opts: { limit?: number; refetchMs?: number } = {}) {
  return useQuery({
    queryKey: liveKeys.list(scope ?? "none"),
    enabled: Boolean(scope),
    queryFn: ({ signal }) => bffFetch<BroadcastList>(`${READ}/${scope}?limit=${opts.limit ?? 20}`, { signal }),
    staleTime: 10_000,
    refetchInterval: opts.refetchMs ?? 20_000,
  });
}

/** Live Discovery: everything live plus the viewer's interests and follows (GL-ADR-044). */
export function useLiveDiscover() {
  return useQuery({
    queryKey: [...liveKeys.list("discover")],
    queryFn: ({ signal }) => bffFetch<LiveDiscover>(`${READ}/discover`, { signal }),
    staleTime: 10_000,
    refetchInterval: 20_000,
  });
}

/** One broadcast; while it is moving (STARTING, ENDING) it refreshes quickly. */
export function useBroadcast(id: string | null) {
  return useQuery({
    queryKey: liveKeys.one(id ?? "none"),
    enabled: Boolean(id),
    queryFn: ({ signal }) => bffFetch<BroadcastDetail>(`${READ}/broadcasts/${id}`, { signal }),
    refetchInterval: (q) => {
      const s = q.state.data?.broadcast.state;
      return s === "STARTING" || s === "ENDING" || s === "RECONNECTING" ? 2_000 : 10_000;
    },
    retry: (n, err) => !(err instanceof BffError && err.status === 404) && n < 2,
  });
}

export function useCreateBroadcast() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (body: {
      origin_type: LiveOrigin;
      community_id?: string;
      channel_id?: string;
      title: string;
      audience: LiveAudience;
      discoverable: boolean;
      orientation: "LANDSCAPE" | "PORTRAIT";
      gifts_enabled: boolean;
      /** Taxonomy key for Live Discovery (GL-ADR-044). */
      topic_key?: string;
    }) => bffFetch<Broadcast>(`${GW}/broadcasts`, { method: "POST", body }),
    onSuccess: () => void qc.invalidateQueries({ queryKey: liveKeys.all }),
  });
}

/** Stage seat (host / cohost): a LiveKit token for the stage room. */
export function joinStage(id: string, displayName: string) {
  return bffFetch<StageSeat>(`${GW}/broadcasts/${id}/stage`, { method: "POST", body: { display_name: displayName } });
}

export function useStartBroadcast() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (b: Pick<Broadcast, "id" | "version">) =>
      bffFetch<Broadcast>(`${GW}/broadcasts/${b.id}/start`, { method: "POST", headers: { "If-Match": String(b.version) } }),
    onSettled: (_d, _e, b) => void qc.invalidateQueries({ queryKey: liveKeys.one(b.id) }),
  });
}

export function useEndBroadcast() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (id: string) => bffFetch<Broadcast>(`${GW}/broadcasts/${id}/end`, { method: "POST" }),
    onSettled: () => void qc.invalidateQueries({ queryKey: liveKeys.all }),
  });
}

export function playbackGrant(id: string, signal?: AbortSignal) {
  return bffFetch<PlaybackGrant>(`${GW}/broadcasts/${id}/playback`, { method: "POST", signal });
}

export function liveTicket(id: string, signal?: AbortSignal) {
  return bffFetch<LiveTicket>(`${GW}/broadcasts/${id}/ticket`, { method: "POST", signal });
}

/** Count a share (invite a friend); the new total lands in the broadcast cache. */
export function useShareBroadcast() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (v: { id: string; channel: "COPY_LINK" | "NATIVE" }) =>
      bffFetch<{ share_count: number }>(`${GW}/broadcasts/${v.id}/shares`, { method: "POST", body: { channel: v.channel } }),
    onSuccess: (r, v) =>
      qc.setQueryData<BroadcastDetail>(liveKeys.one(v.id), (d) => (d ? { ...d, broadcast: { ...d.broadcast, share_count: r.share_count } } : d)),
  });
}

export function useLiveAction() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (a: { id: string; path: "moderation" | "cohosts" | "cohost-invitation"; body: unknown }) =>
      bffFetch<unknown>(`${GW}/broadcasts/${a.id}/${a.path}`, { method: "POST", body: a.body }),
    onSettled: (_d, _e, a) => void qc.invalidateQueries({ queryKey: liveKeys.one(a.id) }),
  });
}
