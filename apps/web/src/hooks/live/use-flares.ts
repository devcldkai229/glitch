"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";

import { bffFetch } from "@/lib/bff/client";
import { refKey, type DailyGrant, type Gift, type GiftEffect, type GiftReceipt, type GiftRef, type Wallet } from "@/lib/live/flares";

const GW = "/api/gw/commerce/v1";

export const flaresKeys = {
  wallet: ["flares", "wallet"] as const,
  gifts: ["flares", "gifts"] as const,
  receipts: ["flares", "receipts"] as const,
  effects: (refs: string) => ["flares", "effects", refs] as const,
};

export function useWallet(enabled = true) {
  return useQuery({
    queryKey: flaresKeys.wallet,
    enabled,
    queryFn: ({ signal }) => bffFetch<Wallet>(`${GW}/wallet`, { signal }),
    staleTime: 15_000,
  });
}

export function useClaimDaily() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: () => bffFetch<DailyGrant>(`${GW}/wallet/daily-grant`, { method: "POST" }),
    onSuccess: (g) => {
      // The answer carries the new balance: show it now, then refresh the rest.
      qc.setQueryData<Wallet>(flaresKeys.wallet, (w) => (w ? { ...w, balance: g.balance, claimed_today: g.granted > 0 || g.already_claimed } : w));
      void qc.invalidateQueries({ queryKey: flaresKeys.wallet });
    },
  });
}

export function useGifts(enabled = true) {
  return useQuery({
    queryKey: flaresKeys.gifts,
    enabled,
    queryFn: ({ signal }) => bffFetch<{ items: Gift[] }>(`${GW}/gifts`, { signal }),
    staleTime: 5 * 60_000,
  });
}

/** Pinned render specs (immutable revisions: cached for the session). */
export function useGiftEffects(refs: GiftRef[]) {
  const keys = [...new Set(refs.map(refKey))].sort().slice(0, 50).join(",");
  return useQuery({
    queryKey: flaresKeys.effects(keys),
    enabled: keys.length > 0,
    queryFn: async ({ signal }) => {
      const r = await bffFetch<{ items: GiftEffect[] }>(`/api/gw/cosmetics/v1/gift-effects?refs=${encodeURIComponent(keys)}`, { signal });
      return Object.fromEntries(r.items.map((e) => [refKey(e), e])) as Record<string, GiftEffect>;
    },
    staleTime: Infinity,
    gcTime: 30 * 60_000,
  });
}

/**
 * Send a gift. The caller makes one Idempotency-Key per user intent and
 * reuses it on retry, so a lost response never charges twice.
 */
export function useSendGift(broadcastId: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (v: { gift: Gift; quantity: number; key: string }) =>
      bffFetch<GiftReceipt>(`${GW}/broadcasts/${broadcastId}/gifts`, {
        method: "POST",
        headers: { "Idempotency-Key": v.key },
        body: { gift_id: v.gift.id, quantity: v.quantity },
      }),
    onSuccess: (r) => {
      qc.setQueryData<Wallet>(flaresKeys.wallet, (w) => (w && typeof r.balance === "number" ? { ...w, balance: r.balance } : w));
      void qc.invalidateQueries({ queryKey: flaresKeys.receipts });
    },
    onError: () => void qc.invalidateQueries({ queryKey: flaresKeys.wallet }),
  });
}

export function useReceipts(enabled: boolean) {
  return useQuery({
    queryKey: flaresKeys.receipts,
    enabled,
    queryFn: ({ signal }) => bffFetch<{ items: GiftReceipt[]; next_cursor: string | null }>(`${GW}/me/gift-receipts?limit=10`, { signal }),
    staleTime: 10_000,
  });
}
