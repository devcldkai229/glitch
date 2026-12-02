import type { Bilingual, RenderSpec } from "@/lib/cosmetics/types";

/** A pinned Cosmetics gift effect (GL-ADR-042): revisions never change. */
export type GiftRef = { item_id: string; revision: number };

export type GiftTier = "SMALL" | "MEDIUM" | "LARGE" | "EPIC";

export type Gift = { id: string; sku: string; name: Bilingual; price: number; tier: GiftTier; effect: GiftRef };

/** A viewer's Coins (ledger unit FLARE_CREDIT) and free gift sends. */
export type Wallet = {
  balance: number;
  unit: "FLARE_CREDIT";
  simulated: true;
  claimed_today: boolean;
  daily_grant: number;
  cap: number;
  next_grant_at: string;
  /** Free sends left per gift (the first top-up's welcome gift). */
  vouchers?: { gift_sku: string; uses_left: number }[];
};

/** Coin top-ups (GL-ADR-043). */
export type TopupPackage = { code: string; coins: number; amount_vnd: number; bonus: number };
export type TopupMethod = "CARD" | "PAYOS";
export type TopupOffer = {
  packages: TopupPackage[];
  first_topup: boolean;
  bonus_percent: number;
  welcome_gift: { id: string; sku: string; name: Bilingual; effect: GiftRef } | null;
  methods: TopupMethod[];
  currency: "VND";
};
export type TopupOrder = {
  id: string;
  package: string;
  coins: number;
  bonus_coins: number;
  amount_vnd: number;
  method: TopupMethod;
  state: "PENDING" | "PAID" | "CANCELLED" | "EXPIRED" | "FAILED" | "REFUNDED";
  /** Why a REFUNDED order's money went back (GL-ADR-058). */
  refund_reason?: string | null;
  first_topup: boolean;
  card?: { brand: string; last4: string };
  checkout_url?: string;
  welcome_gift_sku?: string;
  paid_at?: string;
  created_at: string;
  balance?: number;
};
export type CardForm = { number: string; cvc: string; name: string; expiry: string };

/** "1234567812345678" → "1234 5678 1234 5678" (max 19 digits). */
export function formatCardNumber(v: string): string {
  return v
    .replace(/\D/g, "")
    .slice(0, 19)
    .replace(/(.{4})/g, "$1 ")
    .trim();
}

/** Typing "1226" gives "12/26" (month / two-digit year). */
export function formatExpiry(v: string): string {
  const d = v.replace(/\D/g, "").slice(0, 4);
  return d.length > 2 ? `${d.slice(0, 2)}/${d.slice(2)}` : d;
}

/** Luhn check (a hint for the form; Commerce decides). */
export function luhnOk(number: string): boolean {
  const d = number.replace(/\D/g, "");
  if (d.length < 13 || d.length > 19) return false;
  let sum = 0;
  let dbl = false;
  for (let i = d.length - 1; i >= 0; i--) {
    let n = d.charCodeAt(i) - 48;
    if (dbl) {
      n *= 2;
      if (n > 9) n -= 9;
    }
    sum += n;
    dbl = !dbl;
  }
  return sum % 10 === 0;
}

/** "12/26" is valid through December 2026. */
export function expiryOk(v: string, now = new Date()): boolean {
  const m = /^(\d{2})\/(\d{2})$/.exec(v);
  if (!m) return false;
  const month = Number(m[1]);
  const year = 2000 + Number(m[2]);
  if (month < 1 || month > 12) return false;
  return new Date(Date.UTC(year, month, 1)) > now;
}

export function cardOk(c: CardForm, now = new Date()): boolean {
  return luhnOk(c.number) && /^\d{3,4}$/.test(c.cvc) && c.name.trim().length >= 2 && expiryOk(c.expiry, now);
}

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
