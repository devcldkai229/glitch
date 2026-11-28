/** Cosmetics wire types (GL-ADR-034), as Cosmetics returns them through /api/gw/cosmetics. */

export type RenderSpec = {
  asset: string;
  colors?: string[];
  scale?: number;
  opacity?: number;
  /** Designer Studio placement (GL-ADR-035). */
  anchor?: "center" | "top" | "bottom" | "left" | "right";
  offset?: [number, number];
  /** Premium entrance (GL-ADR-036, LEGENDARY entrance items only). */
  shake?: "soft" | "strong";
  cinematic?: boolean;
};

export type SlotKey =
  | "avatar.frame"
  | "avatar.aura"
  | "nameplate.base"
  | "profile.frame"
  | "profile.effect"
  | "community.entrance"
  | "message.first";

export const SLOT_ORDER: SlotKey[] = [
  "avatar.frame",
  "avatar.aura",
  "nameplate.base",
  "profile.frame",
  "profile.effect",
  "community.entrance",
  "message.first",
];

export type Equipped = { item: string; kind: string; revision: number; render: RenderSpec };

export type Loadout = { user_id: string; version: number; slots: Partial<Record<SlotKey, Equipped>> };

export type Bilingual = { en: string; vi: string };

export type CatalogItem = {
  slug: string;
  kind: string;
  collection: string;
  rarity: "COMMON" | "RARE" | "EPIC" | "LEGENDARY";
  name: Bilingual;
  status: string;
  revision: number;
  render: RenderSpec;
  slots: SlotKey[];
  /** LAUNCH_GIFT (free) or PACK_ONLY (Designer Studio items, sold inside packs). */
  acquire: { type: string };
  origin?: "CATALOG" | "DESIGNER";
};

export type Price = { amount_minor: number; currency: "USD" | "VND" };

export type CatalogCollection = {
  slug: string;
  theme: string;
  colors: string[];
  name: Bilingual;
  description: Bilingual;
  origin?: "CATALOG" | "DESIGNER";
};

export type CatalogSet = {
  slug: string;
  collection: string;
  name: Bilingual;
  slots: Partial<Record<SlotKey, string>>;
  origin?: "CATALOG" | "DESIGNER";
  /** List price (null or 0: free). Buying opens with Commerce. */
  price?: Price | null;
  /** LAUNCH_GIFT (claim free) or PRICE (listed, not on sale yet). */
  acquire?: { type: string };
};

export type Catalog = { collections: CatalogCollection[]; items: CatalogItem[]; sets: CatalogSet[]; slots: SlotKey[] };

export type Trigger = {
  trigger_id: string;
  kind: "entrance" | "first_message" | "voice_join";
  user_id: string;
  community_id: string;
  channel_id?: string;
  message_id?: string;
  item: string;
  revision: number;
  render: RenderSpec;
  expires_at: string;
  /** Local previews only (Studio / Designer Studio): who to show. */
  preview_name?: string;
  preview_seed?: string | null;
};
