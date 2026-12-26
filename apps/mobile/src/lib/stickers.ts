/**
 * Stickers (the catalog the web uses): packs, a pack's stickers 48 at a
 * time, recents, favorites and search, through the same /api/messaging
 * routes. Sticker bytes come from /api/stickers/file/{id} (session required).
 */
import type { StickerWire } from "@glitch/client/messaging/wire";
import { useInfiniteQuery, useQuery } from "@tanstack/react-query";
import { api, BFF_URL } from "./api";

export type StickerPack = {
  id: string;
  slug: string;
  name: string;
  name_vi: string;
  kind: "EMOJI" | "STICKER";
  animated: boolean;
  sticker_count: number;
  tray_sticker_id: string | null;
};

export type StickerItem = {
  id: string;
  pack_id: string;
  name: string;
  name_vi: string;
  emoji: string | null;
  animated: boolean;
  width: number;
  height: number;
};

type Items<T> = { items: T[] };
type Page = { items: StickerItem[]; next_cursor: string | null };
const enc = encodeURIComponent;
const m = (path: string) => `/api/messaging/${path}`;

export const stickerKeys = {
  packs: ["stickers", "packs"] as const,
  pack: (id: string) => ["stickers", "pack", id] as const,
  recents: ["stickers", "recents"] as const,
  search: (q: string) => ["stickers", "search", q] as const,
};

/** URL of a sticker's bytes (`thumb`: the still frame, for reduced motion and grids). */
export function stickerUrl(id: string, thumb = false): string {
  return `${BFF_URL}/api/stickers/file/${enc(id)}${thumb ? "?v=thumb" : ""}`;
}

/** The wire shape a message carries, for the optimistic row. */
export function toWire(s: StickerItem, packName?: string): StickerWire {
  return { id: s.id, pack_id: s.pack_id, pack_name: packName, name: s.name, name_vi: s.name_vi, emoji: s.emoji, animated: s.animated, width: s.width, height: s.height };
}

export function useStickerPacks(enabled: boolean) {
  return useQuery({ queryKey: stickerKeys.packs, enabled, staleTime: 10 * 60_000, queryFn: () => api<Items<StickerPack>>("GET", m("sticker-packs")) });
}

export function useStickerPack(packId: string | null) {
  return useInfiniteQuery({
    queryKey: stickerKeys.pack(packId ?? ""),
    enabled: Boolean(packId),
    staleTime: 10 * 60_000,
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (last: Page) => last.next_cursor ?? undefined,
    queryFn: ({ pageParam }) => api<Page>("GET", m(`sticker-packs/${enc(packId ?? "")}/stickers`), { query: { after: pageParam } }),
  });
}

export function useStickerRecents(enabled: boolean) {
  return useQuery({ queryKey: stickerKeys.recents, enabled, queryFn: () => api<Items<StickerItem>>("GET", m("me/sticker-recents")) });
}

export function useStickerSearch(q: string) {
  const term = q.trim();
  return useQuery({
    queryKey: stickerKeys.search(term.toLowerCase()),
    enabled: term.length >= 1,
    staleTime: 60_000,
    queryFn: () => api<Items<StickerItem>>("GET", m("stickers/search"), { query: { q: term } }),
  });
}
