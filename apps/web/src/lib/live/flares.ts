import type { Bilingual, RenderSpec } from "@/lib/cosmetics/types";

/** A pinned Cosmetics gift effect (GL-ADR-042): revisions never change. */
export type GiftRef = { item_id: string; revision: number };

export type GiftTier = "SMALL" | "MEDIUM" | "LARGE" | "EPIC";

export type Gift = { id: string; sku: string; name: Bilingual; price: number; tier: GiftTier; effect: GiftRef };

/** Simulated credits only: no purchase, no payout, no withdrawal. */
export type Wallet = {
  balance: number;
  unit: "FLARE_CREDIT";
  simulated: true;
  claimed_today: boolean;
  daily_grant: number;
  cap: number;
  next_grant_at: string;
};

export type DailyGrant = { granted: number; balance: number; already_claimed: boolean };

export type GiftReceipt = {
  id: string;
  transaction_id: string;
  broadcast_id: string;
  recipient_id: string;
  gift_id: string;
  sku: string;
  quantity: number;
  unit_price: number;
  total: number;
  effect: GiftRef;
  state: "COMMITTED" | "REFUNDED";
  created_at: string;
  /** Sender balance right after a send (send responses only). */
  balance?: number;
};

export type GiftEffect = { item_id: string; slug: string; revision: number; rarity: string; name: Bilingual; render: RenderSpec };

/** Live-lane gift frame (Commerce relay; never sampled, deduplicated by the lane). */
export type GiftFrame = {
  type: "gift";
  gift_send_id: string;
  sender_id: string;
  sku: string;
  tier: GiftTier;
  quantity: number;
  effect: GiftRef;
  at: string;
};

export const refKey = (r: GiftRef) => `${r.item_id}:${r.revision}`;

export const GIFT_QUANTITIES = [1, 5, 10] as const;

/** SVGA gifts: share of the player height per tier (full-height entries for EPIC). */
export const TIER_HEIGHT: Record<GiftTier, number> = { SMALL: 35, MEDIUM: 55, LARGE: 75, EPIC: 96 };

/** Sprite size per tier: bigger gifts take more of the player. */
export const TIER_TARGET: Record<GiftTier, number> = { SMALL: 160, MEDIUM: 220, LARGE: 300, EPIC: 380 };

export function isGiftFrame(f: { type: string }): f is GiftFrame {
  const g = f as Partial<GiftFrame>;
  return f.type === "gift" && typeof g.gift_send_id === "string" && typeof g.sku === "string";
}
