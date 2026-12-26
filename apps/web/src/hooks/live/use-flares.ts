"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";

import { bffFetch } from "@/lib/bff/client";
import {
  refKey,
  type CardForm,
  type DailyGrant,
  type Gift,
  type GiftEffect,
  type GiftReceipt,
  type GiftRef,
  type TopupMethod,
  type TopupOffer,
  type TopupOrder,
  type Wallet,
} from "@/lib/live/flares";

const GW = "/api/gw/commerce/v1";

export const flaresKeys = {
  wallet: ["flares", "wallet"] as const,
  gifts: ["flares", "gifts"] as const,
  receipts: ["flares", "receipts"] as const,
  effects: (refs: string) => ["flares", "effects", refs] as const,
  offer: ["flares", "topup-offer"] as const,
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
/** Refs per gift-effects call: each is "<uuid>:<rev>" (~39 chars with the comma). */
const REFS_PER_CALL = 10;

export function useGiftEffects(refs: GiftRef[]) {
  const keys = [...new Set(refs.map(refKey))].sort().slice(0, 50).join(",");
  return useQuery({
    queryKey: flaresKeys.effects(keys),
    enabled: keys.length > 0,
    queryFn: async ({ signal }) => {
      // The BFF bounds one query value at 500 chars (~12 refs), so ask in
      // chunks, all at once.
      const all = keys.split(",");
      const chunks: string[] = [];
      for (let i = 0; i < all.length; i += REFS_PER_CALL) chunks.push(all.slice(i, i + REFS_PER_CALL).join(","));
      const parts = await Promise.all(
        chunks.map((c) => bffFetch<{ items: GiftEffect[] }>(`/api/gw/cosmetics/v1/gift-effects?refs=${encodeURIComponent(c)}`, { signal })),
      );
      return Object.fromEntries(parts.flatMap((r) => r.items.map((e) => [refKey(e), e]))) as Record<string, GiftEffect>;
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
    mutationFn: (v: { gift: Gift; quantity: number; key: string; voucher?: boolean }) =>
      bffFetch<GiftReceipt>(`${GW}/broadcasts/${broadcastId}/gifts`, {
        method: "POST",
        headers: { "Idempotency-Key": v.key },
        body: { gift_id: v.gift.id, quantity: v.quantity, use_voucher: Boolean(v.voucher) },
      }),
    onSuccess: (r, v) => {
      qc.setQueryData<Wallet>(flaresKeys.wallet, (w) => (w && typeof r.balance === "number" ? { ...w, balance: r.balance } : w));
      // A free send used a voucher: refresh what is left.
      if (v.voucher) void qc.invalidateQueries({ queryKey: flaresKeys.wallet });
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

/** Coin packages and the first top-up offer (GL-ADR-043). */
export function useTopupOffer(enabled = true) {
  return useQuery({
    queryKey: flaresKeys.offer,
    enabled,
    queryFn: ({ signal }) => bffFetch<TopupOffer>(`${GW}/topups/offer`, { signal }),
    staleTime: 30_000,
  });
}

function onSettled(qc: ReturnType<typeof useQueryClient>, o: TopupOrder) {
  if (o.state !== "PAID") return;
  qc.setQueryData<Wallet>(flaresKeys.wallet, (w) => (w && typeof o.balance === "number" ? { ...w, balance: o.balance } : w));
  void qc.invalidateQueries({ queryKey: flaresKeys.wallet });
  void qc.invalidateQueries({ queryKey: flaresKeys.offer });
}

/**
 * Start a top-up. One Idempotency-Key per intent (reused on retry): a card
 * top-up is credited once even if the answer is lost; PayOS returns a link.
 */
export function useTopup() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (v: { pkg: string; method: TopupMethod; card?: CardForm; key: string }) =>
      bffFetch<TopupOrder>(`${GW}/topups`, {
        method: "POST",
        headers: { "Idempotency-Key": v.key },
        body: { package: v.pkg, method: v.method, card: v.card },
      }),
    onSuccess: (o) => onSettled(qc, o),
  });
}

/** After PayOS: Commerce reads the payment status from PayOS and credits once. */
export function useConfirmTopup() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (id: string) => bffFetch<TopupOrder>(`${GW}/topups/${id}/confirm`, { method: "POST" }),
    onSuccess: (o) => onSettled(qc, o),
  });
}
