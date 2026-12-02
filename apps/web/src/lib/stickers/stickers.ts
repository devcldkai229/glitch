"use client";

import { useInfiniteQuery, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";

import type { MessageSticker } from "@/data/community/types";
import { messagingCall } from "@/lib/messaging/live-client";

export type StickerPackWire = {
  id: string;
  slug: string;
  name: string;
  name_vi: string;
  kind: "EMOJI" | "STICKER";
  category: string;
  source: "NOTO" | "MSSGS" | "INBT" | "GLITCH";
  license: string;
  attribution: string;
  source_url: string;
  animated: boolean;
  sticker_count: number;
  tray_sticker_id: string | null;
};

export type StickerItemWire = {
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
type Page = { items: StickerItemWire[]; next_cursor: string | null };

const enc = encodeURIComponent;

export const stickerKeys = {
  packs: ["stickers", "packs"] as const,
  pack: (id: string) => ["stickers", "pack", id] as const,
  search: (q: string) => ["stickers", "search", q] as const,
  favorites: ["stickers", "favorites"] as const,
  recents: ["stickers", "recents"] as const,
};

/** Same-origin URL of a sticker's bytes (cached for a year by content hash). */
export function stickerSrc(id: string, thumb = false): string {
  return `/api/stickers/file/${enc(id)}${thumb ? "?v=thumb" : ""}`;
}

export function toMessageSticker(s: StickerItemWire, packName?: string): MessageSticker {
  return {
    id: s.id, packId: s.pack_id, packName, name: s.name, nameVi: s.name_vi, emoji: s.emoji,
    animated: s.animated, width: s.width, height: s.height,
  };
}

export function useStickerPacks(enabled: boolean) {
  return useQuery({
    queryKey: stickerKeys.packs,
    queryFn: () => messagingCall<Items<StickerPackWire>>("GET", "sticker-packs"),
    enabled,
    staleTime: 10 * 60_000,
  });
}

/** One pack, 48 stickers per page, next page only when the grid scrolls near the end. */
export function useStickerPack(packId: string | null) {
  return useInfiniteQuery({
    queryKey: stickerKeys.pack(packId ?? ""),
    queryFn: ({ pageParam }) =>
      messagingCall<Page>("GET", `sticker-packs/${enc(packId ?? "")}/stickers`, {
        query: { after: pageParam ?? undefined },
      }),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (last) => last.next_cursor ?? undefined,
    enabled: Boolean(packId),
    staleTime: 10 * 60_000,
  });
}

export function useStickerSearch(q: string) {
  const term = q.trim();
  return useQuery({
    queryKey: stickerKeys.search(term.toLowerCase()),
    queryFn: () => messagingCall<Items<StickerItemWire>>("GET", "stickers/search", { query: { q: term } }),
    enabled: term.length >= 1,
    staleTime: 60_000,
  });
}

export function useStickerFavorites(enabled: boolean) {
  return useQuery({
    queryKey: stickerKeys.favorites,
    queryFn: () => messagingCall<Items<StickerItemWire>>("GET", "me/sticker-favorites"),
    enabled,
  });
}

export function useStickerRecents(enabled: boolean) {
  return useQuery({
    queryKey: stickerKeys.recents,
    queryFn: () => messagingCall<Items<StickerItemWire>>("GET", "me/sticker-recents"),
    enabled,
  });
}

/** Toggle a favorite with an optimistic list update (rolled back on error). */
export function useToggleFavorite() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ sticker, on }: { sticker: StickerItemWire; on: boolean }) =>
      messagingCall<void>(on ? "PUT" : "DELETE", `me/sticker-favorites/${enc(sticker.id)}`),
    onMutate: async ({ sticker, on }) => {
      await qc.cancelQueries({ queryKey: stickerKeys.favorites });
      const prev = qc.getQueryData<Items<StickerItemWire>>(stickerKeys.favorites);
      const items = (prev?.items ?? []).filter((s) => s.id !== sticker.id);
      qc.setQueryData(stickerKeys.favorites, { items: on ? [sticker, ...items] : items });
      return { prev };
    },
    onError: (_e, _v, ctx) => {
      if (ctx?.prev) qc.setQueryData(stickerKeys.favorites, ctx.prev);
    },
    onSettled: () => void qc.invalidateQueries({ queryKey: stickerKeys.favorites }),
  });
}
