/**
 * Shop and Studio data (GL-ADR-034/057), the same routes as the web
 * (hooks/cosmetics/use-cosmetics.ts, use-buy-pack.ts): the catalog, what the
 * viewer owns, their loadout, free claims, equipping, wearing a set, and
 * buying a priced pack with Coins through Commerce. No top-up here: Coins are
 * bought on the web (owner decision 2026-12-18).
 */
import type { Catalog, Loadout, SlotKey } from "@glitch/client/cosmetics/types";
import { useMutation, useQuery } from "@tanstack/react-query";
import { t } from "@/i18n";
import { api, ApiError } from "./api";
import { liveKeys } from "./live";
import { queryClient } from "./query";

const GW = "/api/gw/cosmetics/v1";

export const shopKeys = {
  catalog: ["cosmetics", "catalog"] as const,
  inventory: ["cosmetics", "inventory"] as const,
  /** Shared with lib/fx.ts (the triggers read the viewer's loadout). */
  mine: ["my-loadout"] as const,
};

export function useCatalog() {
  return useQuery({ queryKey: shopKeys.catalog, staleTime: 5 * 60_000, queryFn: () => api<Catalog>("GET", `${GW}/catalog`) });
}

export function useInventory() {
  return useQuery({
    queryKey: shopKeys.inventory,
    staleTime: 30_000,
    queryFn: async () => new Set((await api<{ items: { item: string }[] }>("GET", `${GW}/me/inventory`)).items.map((i) => i.item)),
  });
}

export function useMyLoadout() {
  return useQuery({ queryKey: shopKeys.mine, staleTime: 60_000, queryFn: () => api<Loadout>("GET", `${GW}/me/loadout`) });
}

function afterLoadout(l: Loadout) {
  queryClient.setQueryData(shopKeys.mine, l);
  queryClient.setQueryData(["loadout", l.user_id], l);
}

export function useClaim() {
  return useMutation({
    mutationFn: (body: { items?: string[]; set?: string }) => api<{ granted: string[] }>("POST", `${GW}/me/claims`, { body }),
    onSuccess: () => void queryClient.invalidateQueries({ queryKey: shopKeys.inventory }),
  });
}

export function useSetLoadout() {
  return useMutation({
    mutationFn: (body: { expected_version: number; slots: Partial<Record<SlotKey, string | null>> }) => api<Loadout>("PUT", `${GW}/me/loadout`, { body }),
    onSuccess: afterLoadout,
    onError: () => void queryClient.invalidateQueries({ queryKey: shopKeys.mine }),
  });
}

export function useApplySet() {
  return useMutation({
    mutationFn: (body: { set: string; expected_version: number }) => api<Loadout>("POST", `${GW}/me/loadout/apply-set`, { body }),
    onSuccess: afterLoadout,
    onError: () => void queryClient.invalidateQueries({ queryKey: shopKeys.mine }),
  });
}

/** A pack order (GL-ADR-057). PAID: Coins taken, items still being granted. */
export type PackOrder = {
  id: string;
  pack: string;
  price_coins: number;
  state: "PENDING" | "PAID" | "COMPLETED" | "REFUNDED" | "FAILED";
  failure_code: string | null;
  balance: number;
};
const settled = (o: PackOrder) => o.state === "COMPLETED" || o.state === "REFUNDED" || o.state === "FAILED";

/**
 * Buys a pack with Coins. Commerce runs the saga in the request; a PAID
 * answer is polled for up to 10 s. The caller keeps one key per purchase
 * intent and reuses it on retry, so a lost answer never charges twice.
 */
export function useBuyPack() {
  return useMutation({
    mutationFn: async ({ pack, key }: { pack: string; key: string }) => {
      let o = await api<PackOrder>("POST", "/api/gw/commerce/v1/pack-orders", { body: { pack }, headers: { "Idempotency-Key": key } });
      for (let i = 0; i < 10 && !settled(o); i++) {
        await new Promise((r) => setTimeout(r, 1_000));
        o = await api<PackOrder>("GET", `/api/gw/commerce/v1/pack-orders/${encodeURIComponent(o.id)}`);
      }
      return o;
    },
    onSettled: () => {
      void queryClient.invalidateQueries({ queryKey: liveKeys.wallet });
      void queryClient.invalidateQueries({ queryKey: shopKeys.inventory });
    },
  });
}

export { isPriced, packItems, packsOf, previewLoadout, type Pack } from "./shop-helpers";

/** A Cosmetics refusal as a sentence. */
export function shopError(err: unknown): string {
  const code = err instanceof ApiError ? err.code : "";
  if (code === "VERSION_CONFLICT") return t("shop.errors.conflict");
  if (code === "NOT_OWNED") return t("shop.errors.notOwned");
  return t("shop.errors.generic");
}
