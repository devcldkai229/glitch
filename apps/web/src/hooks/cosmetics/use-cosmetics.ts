"use client";

import { useMutation, useQuery, useQueryClient, type QueryClient } from "@tanstack/react-query";
import { useAppSession } from "@/hooks/use-app-session";
import { useSyncExternalStore } from "react";

import { bffFetch } from "@/lib/bff/client";
import type { Catalog, Loadout, SlotKey } from "@/lib/cosmetics/types";

const GW = "/api/gw/cosmetics/v1";

export const cosmeticsKeys = {
  catalog: ["cosmetics", "catalog"] as const,
  inventory: ["cosmetics", "inventory"] as const,
  mine: ["cosmetics", "loadout", "me"] as const,
  loadout: (userId: string) => ["cosmetics", "loadout", userId] as const,
};

export function useCatalog() {
  return useQuery({
    queryKey: cosmeticsKeys.catalog,
    queryFn: ({ signal }) => bffFetch<Catalog>(`${GW}/catalog`, { signal }),
    staleTime: 10 * 60_000,
    gcTime: 60 * 60_000,
  });
}

export function useInventory() {
  return useQuery({
    queryKey: cosmeticsKeys.inventory,
    queryFn: ({ signal }) => bffFetch<{ items: { item: string; acquired_at: string }[] }>(`${GW}/me/inventory`, { signal }),
    staleTime: 60_000,
    select: (d) => new Set(d.items.map((i) => i.item)),
  });
}

export function useMyLoadout() {
  return useQuery({
    queryKey: cosmeticsKeys.mine,
    queryFn: ({ signal }) => bffFetch<Loadout>(`${GW}/me/loadout`, { signal }),
    staleTime: 60_000,
  });
}

function afterLoadout(qc: QueryClient, l: Loadout) {
  qc.setQueryData(cosmeticsKeys.mine, l);
  qc.setQueryData(cosmeticsKeys.loadout(l.user_id), l);
}

export function useClaim() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (body: { items?: string[]; set?: string }) =>
      bffFetch<{ granted: string[] }>(`${GW}/me/claims`, { method: "POST", body }),
    onSuccess: () => void qc.invalidateQueries({ queryKey: cosmeticsKeys.inventory }),
  });
}

export function useSetLoadout() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (body: { expected_version: number; slots: Partial<Record<SlotKey, string | null>> }) =>
      bffFetch<Loadout>(`${GW}/me/loadout`, { method: "PUT", body }),
    onSuccess: (l) => afterLoadout(qc, l),
    onError: () => void qc.invalidateQueries({ queryKey: cosmeticsKeys.mine }),
  });
}

export function useApplySet() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (body: { set: string; expected_version: number }) =>
      bffFetch<Loadout>(`${GW}/me/loadout/apply-set`, { method: "POST", body }),
    onSuccess: (l) => afterLoadout(qc, l),
    onError: () => void qc.invalidateQueries({ queryKey: cosmeticsKeys.mine }),
  });
}

/* ---- Public loadouts of other people, batched ---------------------------- */

type Waiter = { resolve: (l: Loadout | null) => void; reject: (e: unknown) => void };
const pending = new Map<string, Waiter[]>();
let timer: ReturnType<typeof setTimeout> | null = null;

async function flush() {
  timer = null;
  const batch = [...pending.entries()].slice(0, 100);
  for (const [id] of batch) pending.delete(id);
  if (pending.size > 0) timer = setTimeout(() => void flush(), 0);
  try {
    const res = await bffFetch<{ items: Loadout[] }>(`${GW}/loadouts/batch`, {
      method: "POST",
      body: { user_ids: batch.map(([id]) => id) },
    });
    const by = new Map(res.items.map((l) => [l.user_id, l]));
    for (const [id, ws] of batch) ws.forEach((w) => w.resolve(by.get(id) ?? null));
  } catch (e) {
    for (const [, ws] of batch) ws.forEach((w) => w.reject(e));
  }
}

function loadOne(userId: string): Promise<Loadout | null> {
  return new Promise((resolve, reject) => {
    const ws = pending.get(userId) ?? [];
    ws.push({ resolve, reject });
    pending.set(userId, ws);
    if (!timer) timer = setTimeout(() => void flush(), 40);
  });
}

const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

/** Someone's public loadout (null when they wear nothing). Batched per tick. */
export function useLoadout(userId: string | undefined | null) {
  const prefs = useCosmeticPrefs();
  const me = useAppSession().data?.userId;
  const enabled = Boolean(userId && UUID.test(userId)) && (prefs.showOthers || userId === me);
  const q = useQuery({
    queryKey: cosmeticsKeys.loadout(userId ?? ""),
    queryFn: () => loadOne(userId as string),
    enabled,
    staleTime: 2 * 60_000,
    gcTime: 10 * 60_000,
    retry: false,
  });
  return enabled ? (q.data ?? null) : null;
}

/* ---- Viewer preferences (this browser only) ------------------------------ */

export type CosmeticPrefs = { showOthers: boolean; playEffects: boolean; allowShake: boolean };
const PREFS_KEY = "glitch.cosmetics.prefs";
const DEFAULT_PREFS: CosmeticPrefs = { showOthers: true, playEffects: true, allowShake: true };
let prefsCache: CosmeticPrefs | null = null;
const prefListeners = new Set<() => void>();

function readPrefs(): CosmeticPrefs {
  if (prefsCache) return prefsCache;
  try {
    const raw = window.localStorage.getItem(PREFS_KEY);
    prefsCache = raw ? { ...DEFAULT_PREFS, ...(JSON.parse(raw) as Partial<CosmeticPrefs>) } : DEFAULT_PREFS;
  } catch {
    prefsCache = DEFAULT_PREFS;
  }
  return prefsCache;
}

export function setCosmeticPrefs(next: Partial<CosmeticPrefs>) {
  prefsCache = { ...readPrefs(), ...next };
  try {
    window.localStorage.setItem(PREFS_KEY, JSON.stringify(prefsCache));
  } catch {
    /* storage blocked: keep in memory */
  }
  prefListeners.forEach((l) => l());
}

export function useCosmeticPrefs(): CosmeticPrefs {
  return useSyncExternalStore(
    (cb) => {
      prefListeners.add(cb);
      return () => prefListeners.delete(cb);
    },
    readPrefs,
    () => DEFAULT_PREFS,
  );
}
