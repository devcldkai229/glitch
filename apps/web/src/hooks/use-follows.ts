"use client";

import { useInfiniteQuery, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";

import { bffFetch } from "@/lib/bff/client";

/** One-way follows (GL-ADR-039). Identity decides; blocks always win. */
const GW = "/api/gw/identity";

export type FollowState = "PENDING" | "ACCEPTED" | null;

export type FollowRelation = {
  user_id: string;
  following: FollowState;
  followed_by: FollowState;
  followers_count: number;
  following_count: number;
};

export type FollowList = "followers" | "following" | "requests" | "sent";

export type FollowItem = {
  user_id: string;
  state: "PENDING" | "ACCEPTED";
  created_at: string;
  user?: { id: string; handle: string; display_name: string; avatar_seed?: string | null };
};

export const followKeys = {
  all: ["follows"] as const,
  relation: (id: string) => ["follows", "relation", id] as const,
  list: (list: FollowList) => ["follows", "list", list] as const,
};

export function useFollowRelation(userId: string | null) {
  return useQuery({
    queryKey: followKeys.relation(userId ?? "none"),
    enabled: Boolean(userId),
    queryFn: ({ signal }) => bffFetch<FollowRelation>(`${GW}/me/follows/${userId}`, { signal }),
    staleTime: 30_000,
  });
}

export function useFollowList(list: FollowList, enabled = true) {
  return useInfiniteQuery({
    queryKey: followKeys.list(list),
    enabled,
    initialPageParam: "",
    queryFn: ({ pageParam, signal }) => {
      const q = new URLSearchParams({ list, limit: "30" });
      if (pageParam) q.set("cursor", pageParam);
      return bffFetch<{ items: FollowItem[]; next_cursor?: string }>(`${GW}/me/follows?${q}`, { signal });
    },
    getNextPageParam: (last) => last.next_cursor || undefined,
    staleTime: 30_000,
  });
}

/** follow / unfollow (also cancels a pending request), accept / remove a follower. */
export function useFollowAction() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (a: { op: "follow" | "unfollow" | "accept" | "remove"; userId: string }) => {
      switch (a.op) {
        case "follow":
          return bffFetch<unknown>(`${GW}/me/follows`, { method: "POST", body: { user_id: a.userId } });
        case "unfollow":
          return bffFetch<unknown>(`${GW}/me/follows/${a.userId}`, { method: "DELETE" });
        case "accept":
          return bffFetch<unknown>(`${GW}/me/followers/${a.userId}/accept`, { method: "POST" });
        case "remove":
          return bffFetch<unknown>(`${GW}/me/followers/${a.userId}`, { method: "DELETE" });
      }
    },
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: followKeys.all });
      // The Following Flow depends on the graph.
      void qc.invalidateQueries({ queryKey: ["glints", "list", "flow"] });
    },
  });
}
