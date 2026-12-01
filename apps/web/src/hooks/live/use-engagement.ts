"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";

import { bffFetch } from "@/lib/bff/client";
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
export type Ranked = { rank: number; user_id: string; coins: number; gifts: number };
export type LiveBoard = { goal: LiveGoal | null; supporters: Ranked[] };
export type LeaderPeriod = "day" | "week";
export type LeaderSide = "creators" | "supporters";
export type Leaderboard = { period: LeaderPeriod; side: LeaderSide; from: string; to: string; items: Ranked[] };

export const engagementKeys = {
  board: (id: string) => ["live", "board", id] as const,
  leaderboard: (period: LeaderPeriod, side: LeaderSide, limit: number) => ["live", "leaderboard", period, side, limit] as const,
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

/** Daily / weekly gift leaderboard (Vietnam calendar); the server caches 30 s. */
export function useLeaderboard(period: LeaderPeriod, side: LeaderSide, limit = 20) {
  return useQuery({
    queryKey: engagementKeys.leaderboard(period, side, limit),
    queryFn: ({ signal }) => bffFetch<Leaderboard>(`${GW}/leaderboards?period=${period}&side=${side}&limit=${limit}`, { signal }),
    staleTime: 30_000,
    refetchInterval: 60_000,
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
