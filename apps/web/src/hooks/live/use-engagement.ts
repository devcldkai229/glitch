"use client";

import { useEffect, useSyncExternalStore } from "react";
import { useMutation, useQueries, useQuery, useQueryClient } from "@tanstack/react-query";

import { bffFetch } from "@/lib/bff/client";
import { boardConnected, subscribeBoard, subscribeBoardStatus } from "@/lib/live/board-socket";
import type { ProfileRef } from "@/lib/community/mappers";

/** Live engagement (GL-ADR-046): goals, top supporters, leaderboards (Commerce). */
const GW = "/api/gw/commerce/v1";

export type GoalItem = { gift_id: string; sku: string; quantity: number; progress: number };
/** A Coin target (null: none) and / or gift targets; reached when every part is. */
export type LiveGoal = {
  id: string;
  title: string;
  target_coins: number | null;
  progress_coins: number;
  items: GoalItem[];
  started_at: string;
  reached: boolean;
};
export type Ranked = { rank: number; user_id: string; coins: number; gifts: number; prev_rank?: number };
export type LiveBoard = { goal: LiveGoal | null; supporters: Ranked[] };
export type LeaderPeriod = "day" | "week" | "month" | "all";
export type HallPeriod = "day" | "week" | "month";
export type LeaderSide = "creators" | "supporters";
/** The caller's place (rank 0: no gift in the window; null: read model down). */
export type MyRank = { rank: number; coins: number; gifts: number; to_next: number; beyond: boolean };
export type Leaderboard = { period: LeaderPeriod; side: LeaderSide; from: string; to: string; items: Ranked[]; me: MyRank | null };
/** A top-3 place of a closed window and the Coins it was rewarded. */
export type Winner = { period: HallPeriod; side: LeaderSide; window_start: string; rank: number; user_id: string; coins: number; gifts: number; reward_coins: number };

export const engagementKeys = {
  board: (id: string) => ["live", "board", id] as const,
  leaderboard: (period: LeaderPeriod, side: LeaderSide, limit: number) => ["live", "leaderboard", period, side, limit] as const,
  hall: (period: HallPeriod, side: LeaderSide) => ["live", "leaderboard-hall", period, side] as const,
  titles: (ids: string) => ["live", "leaderboard-titles", ids] as const,
  profiles: (ids: string) => ["live", "profile-refs", ids] as const,
};

/** A live's goal and top supporters; refreshed on gift / goal frames (see LiveWatch) and every 20 s. */
export function useLiveBoard(broadcastId: string | null) {
  return useQuery({
    queryKey: engagementKeys.board(broadcastId ?? "none"),
    enabled: Boolean(broadcastId),
    queryFn: ({ signal }) => bffFetch<LiveBoard>(`${GW}/broadcasts/${broadcastId}/board?limit=10`, { signal }),
    staleTime: 5_000,
    refetchInterval: 20_000,
    retry: false,
  });
}

export function useSetGoal(broadcastId: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (v: { title: string; target_coins?: number; items?: { gift_id: string; quantity: number }[] }) => bffFetch<LiveGoal>(`${GW}/broadcasts/${broadcastId}/goal`, { method: "PUT", body: v }),
    onSuccess: () => void qc.invalidateQueries({ queryKey: engagementKeys.board(broadcastId) }),
  });
}

export function useEndGoal(broadcastId: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: () => bffFetch<null>(`${GW}/broadcasts/${broadcastId}/goal`, { method: "DELETE" }),
    onSuccess: () => void qc.invalidateQueries({ queryKey: engagementKeys.board(broadcastId) }),
  });
}

/**
 * Gift leaderboard of the current day / week / month (Vietnam calendar) or
 * all time, served from the Redis read model (GL-ADR-047): a gift shows within
 * a few seconds, so an open leaderboard page refreshes every `refreshMs`.
 */
export function useLeaderboard(period: LeaderPeriod, side: LeaderSide, limit = 20, refreshMs = 60_000) {
  // While the push socket is open, changes arrive as hints (GL-ADR-055); the
  // timer only backs it up.
  const pushed = useBoardPush();
  return useQuery({
    queryKey: engagementKeys.leaderboard(period, side, limit),
    queryFn: ({ signal }) => bffFetch<Leaderboard>(`${GW}/leaderboards?period=${period}&side=${side}&limit=${limit}`, { signal }),
    staleTime: Math.min(refreshMs, 30_000),
    refetchInterval: pushed ? Math.max(refreshMs, 60_000) : refreshMs,
    refetchIntervalInBackground: false,
    placeholderData: (prev) => (prev && prev.period === period && prev.side === side ? prev : undefined),
  });
}

/**
 * Leaderboard push (GL-ADR-055): while mounted, a change hint from the live
 * lane refetches every open leaderboard and the Hall of Fame (one shared
 * socket for the whole page). Returns whether the socket is open.
 */
export function useBoardPush(): boolean {
  const qc = useQueryClient();
  useEffect(
    () =>
      subscribeBoard(() => {
        void qc.invalidateQueries({ queryKey: ["live", "leaderboard"] });
        void qc.invalidateQueries({ queryKey: ["live", "leaderboard-hall"] });
      }),
    [qc],
  );
  return useSyncExternalStore(subscribeBoardStatus, boardConnected, () => false);
}

/** Hall of Fame: the top 3 of the latest closed windows (newest first). */
export function useLeaderboardHall(period: HallPeriod, side: LeaderSide, windows = 4) {
  return useQuery({
    queryKey: engagementKeys.hall(period, side),
    queryFn: ({ signal }) => bffFetch<{ items: Winner[]; rewards: Record<"week" | "month", [number, number, number]> }>(`${GW}/leaderboards/hall?period=${period}&side=${side}&windows=${windows}`, { signal }),
    staleTime: 5 * 60_000,
  });
}

/**
 * Recent wins of up to 50 people (badges beside their names). The gateway caps
 * a query value at 500 characters, so ids go in parallel batches of 12.
 */
export function useLeaderboardTitles(ids: string[]) {
  const all = [...new Set(ids)].sort().slice(0, 50);
  const batches: string[] = [];
  for (let i = 0; i < all.length; i += 12) batches.push(all.slice(i, i + 12).join(","));
  return useQueries({
    queries: batches.map((key) => ({
      queryKey: engagementKeys.titles(key),
      queryFn: ({ signal }: { signal: AbortSignal }) => bffFetch<{ items: Winner[] }>(`${GW}/leaderboards/titles?user_ids=${key}`, { signal }).then((r) => r.items),
      staleTime: 10 * 60_000,
    })),
    combine: (results) => ({ data: results.flatMap((r) => r.data ?? []) }),
  });
}

/** Public profile refs (name, handle, avatar) of up to 50 users. */
export function useProfileRefs(ids: string[]) {
  const key = [...new Set(ids)].sort().slice(0, 50).join(",");
  return useQuery({
    queryKey: engagementKeys.profiles(key),
    enabled: key.length > 0,
    queryFn: ({ signal }) => bffFetch<{ profiles: Record<string, ProfileRef> }>(`/api/bff/live/profiles?ids=${key}`, { signal }).then((r) => r.profiles),
    staleTime: 5 * 60_000,
  });
}
