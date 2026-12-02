"use client";

import { useMutation, useQueryClient } from "@tanstack/react-query";

import { cosmeticsKeys } from "@/hooks/cosmetics/use-cosmetics";
import { flaresKeys } from "@/hooks/live/use-flares";
import { bffFetch } from "@/lib/bff/client";

const GW = "/api/gw/commerce/v1";

/** A pack order (GL-ADR-057). PAID: Coins taken, items still being granted. */
export type PackOrder = {
  id: string;
  pack: string;
  price_coins: number;
  state: "PENDING" | "PAID" | "COMPLETED" | "REFUNDED" | "FAILED";
  failure_code: string | null;
  balance: number;
  created_at: string;
  completed_at: string | null;
};

const settled = (o: PackOrder) => o.state === "COMPLETED" || o.state === "REFUNDED" || o.state === "FAILED";

/**
 * Buy a cosmetic pack with Coins. Commerce runs the purchase saga in the
 * request; if Cosmetics was slow the order comes back PAID and is polled
 * (the relay finishes it). The key is the caller's: one per purchase attempt,
 * reused on retry so a lost response never charges twice.
 */
export function useBuyPack() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async ({ pack, key }: { pack: string; key: string }) => {
      let o = await bffFetch<PackOrder>(`${GW}/pack-orders`, { method: "POST", body: { pack }, headers: { "Idempotency-Key": key } });
      for (let i = 0; i < 10 && !settled(o); i++) {
        await new Promise((r) => setTimeout(r, 1_000));
        o = await bffFetch<PackOrder>(`${GW}/pack-orders/${o.id}`);
      }
      return o;
    },
    onSettled: () => {
      void qc.invalidateQueries({ queryKey: flaresKeys.wallet });
      void qc.invalidateQueries({ queryKey: cosmeticsKeys.inventory });
    },
  });
}
