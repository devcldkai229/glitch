/**
 * Live moderation (GL-ADR-045/048) and the gift goal (GL-ADR-046) on the
 * phone, same routes as the web (hooks/live/use-live.ts, use-engagement.ts).
 * Broadcast Control and Commerce decide; the phone only shows the controls.
 */
import { useQuery } from "@tanstack/react-query";
import { api } from "./api";
import { liveKeys } from "./live";
import { queryClient } from "./query";

const BC = "/api/gw/broadcast/v1";
const CM = "/api/gw/commerce/v1";
const enc = encodeURIComponent;

export type Restriction = { user_id: string; kind: "CHAT" | "WATCH"; action: "BAN_CHAT" | "TIMEOUT_CHAT" | "BAN_WATCH"; until?: string; by: string; at: string };
export type ModerationState = {
  slow_mode_seconds: number;
  gifts_enabled: boolean;
  gifts_allowed: boolean;
  moderators: string[];
  restricted: Restriction[];
};
export type ModerateBody = {
  action: "BAN_CHAT" | "UNBAN_CHAT" | "TIMEOUT_CHAT" | "BAN_WATCH" | "UNBAN_WATCH" | "SLOW_MODE" | "DISABLE_GIFTS" | "ENABLE_GIFTS";
  user_id?: string;
  seconds?: number;
  duration_seconds?: number;
};

export type GoalItem = { gift_id: string; sku: string; quantity: number; progress: number };
export type LiveGoal = { id: string; title: string; target_coins: number | null; progress_coins: number; items: GoalItem[]; started_at: string; reached: boolean };
export type LiveBoard = { goal: LiveGoal | null; supporters: { rank: number; user_id: string; coins: number; gifts: number }[] };

export const SLOW_MODES = [0, 5, 10, 30, 60, 120] as const;
export const TIMEOUTS = [60, 600, 3600] as const;
export const MAX_GOAL_GIFTS = 5;

export const modKeys = {
  moderation: (id: string) => ["live", "moderation", id] as const,
  board: (id: string) => ["live", "board", id] as const,
};

export function useModeration(id: string, enabled = true) {
  return useQuery({
    queryKey: modKeys.moderation(id),
    enabled,
    staleTime: 10_000,
    refetchInterval: enabled ? 15_000 : false,
    retry: false,
    queryFn: () => api<ModerationState>("GET", `${BC}/broadcasts/${enc(id)}/moderation`),
  });
}

export function useLiveBoard(id: string, enabled = true) {
  return useQuery({
    queryKey: modKeys.board(id),
    enabled,
    staleTime: 5_000,
    refetchInterval: 20_000,
    retry: false,
    queryFn: () => api<LiveBoard>("GET", `${CM}/broadcasts/${enc(id)}/board`, { query: { limit: 10 } }),
  });
}

const refresh = (id: string) => {
  void queryClient.invalidateQueries({ queryKey: modKeys.moderation(id) });
  void queryClient.invalidateQueries({ queryKey: liveKeys.one(id) });
};

export const liveMod = {
  moderate: (id: string, body: ModerateBody) => api<unknown>("POST", `${BC}/broadcasts/${enc(id)}/moderation`, { body }).finally(() => refresh(id)),
  setModerator: (id: string, userId: string, active: boolean) =>
    api<unknown>("POST", `${BC}/broadcasts/${enc(id)}/moderators`, { body: { user_id: userId, active } }).finally(() => refresh(id)),
  setGoal: (id: string, body: { title: string; target_coins?: number; items?: { gift_id: string; quantity: number }[] }) =>
    api<LiveGoal>("PUT", `${CM}/broadcasts/${enc(id)}/goal`, { body }).finally(() => void queryClient.invalidateQueries({ queryKey: modKeys.board(id) })),
  endGoal: (id: string) => api<null>("DELETE", `${CM}/broadcasts/${enc(id)}/goal`).finally(() => void queryClient.invalidateQueries({ queryKey: modKeys.board(id) })),
};

export { goalPercent } from "./goal";
