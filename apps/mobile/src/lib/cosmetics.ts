/**
 * Profile cosmetics (GL-ADR-034) as static art on the phone: people's public
 * loadouts, batched like the web (one request per 40 ms for up to 100
 * people), and sprite sheets loaded once per asset. Animated sprites, scene
 * layers and SVGA are not drawn here (GL-ADR-069 defers them).
 */
import { useQuery } from "@tanstack/react-query";
import { assetBase, staticFrame, type Sheet } from "@glitch/client/cosmetics/sprite-math";
import type { Loadout } from "@glitch/client/cosmetics/types";
import { api, BFF_URL, sessionHeaders } from "./api";

type Waiter = { resolve: (l: Loadout | null) => void; reject: (e: unknown) => void };
const pending = new Map<string, Waiter[]>();
let timer: ReturnType<typeof setTimeout> | null = null;

async function flush() {
  timer = null;
  const batch = [...pending.entries()].slice(0, 100);
  for (const [id] of batch) pending.delete(id);
  if (pending.size > 0) timer = setTimeout(() => void flush(), 0);
  try {
    const res = await api<{ items: Loadout[] }>("POST", "/api/gw/cosmetics/v1/loadouts/batch", {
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

/** Someone's public loadout (null when they wear nothing or it failed). */
export function useLoadout(userId: string | null | undefined): Loadout | null {
  const enabled = !!userId && UUID.test(userId);
  const q = useQuery({
    queryKey: ["loadout", userId ?? ""],
    queryFn: () => loadOne(userId!),
    enabled,
    staleTime: 2 * 60_000,
    gcTime: 10 * 60_000,
    retry: false,
  });
  return enabled ? (q.data ?? null) : null;
}

export type LoadedSheet = { sheet: Sheet; png: string; frame: number; headers?: Record<string, string> };

/** sheet.json of an asset key (bundled PVFX or a Designer upload), cached for the session. */
export function useSheet(asset: string | undefined): LoadedSheet | null {
  const base = asset ? assetBase(asset) : null;
  const q = useQuery({
    queryKey: ["sheet", asset ?? ""],
    enabled: !!base,
    staleTime: Infinity,
    gcTime: 30 * 60_000,
    retry: 1,
    queryFn: async (): Promise<LoadedSheet | null> => {
      const uploaded = base!.startsWith("/api/");
      const headers = uploaded ? sessionHeaders() : undefined;
      const res = await fetch(`${BFF_URL}${base}/sheet.json`, { headers });
      if (!res.ok) return null;
      const sheet = (await res.json()) as Sheet;
      if (!sheet?.frames?.length || !sheet.w || !sheet.h) return null;
      return { sheet, png: `${BFF_URL}${base}/sheet.png`, frame: staticFrame(sheet), headers };
    },
  });
  return base ? (q.data ?? null) : null;
}
