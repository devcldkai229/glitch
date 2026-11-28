/** Cosmetics wire types (GL-ADR-034), as Cosmetics returns them through /api/gw/cosmetics. */

export type RenderSpec = {
  asset: string;
  colors?: string[];
  scale?: number;
  opacity?: number;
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
  acquire: { type: string };
};

export type CatalogCollection = { slug: string; theme: string; colors: string[]; name: Bilingual; description: Bilingual };

export type CatalogSet = { slug: string; collection: string; name: Bilingual; slots: Partial<Record<SlotKey, string>> };

export type Catalog = { collections: CatalogCollection[]; items: CatalogItem[]; sets: CatalogSet[]; slots: SlotKey[] };

export type Trigger = {
  trigger_id: string;
  kind: "entrance" | "first_message";
  user_id: string;
  community_id: string;
  channel_id?: string;
  message_id?: string;
  item: string;
  revision: number;
  render: RenderSpec;
  expires_at: string;
};
