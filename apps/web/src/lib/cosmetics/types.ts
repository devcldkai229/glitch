/** Cosmetics wire types (GL-ADR-034), as Cosmetics returns them through /api/gw/cosmetics. */

/** A→B motion of a scene layer (fractions of the host box). */
export type Motion = {
  from: [number, number];
  to: [number, number];
  duration_ms: number;
  easing?: "linear" | "ease-in" | "ease-out" | "ease-in-out";
  repeat?: "loop" | "pingpong" | "once";
  delay_ms?: number;
};

export type SceneLayerType = "sprite" | "glow" | "vignette" | "gradient" | "rays" | "sparkles" | "beam" | "ring";
export type Blend = "normal" | "screen" | "lighten" | "multiply" | "overlay" | "soft-light" | "color-dodge";
export type LayerAnim = "none" | "pulse" | "spin" | "float" | "flicker" | "sweep" | "twinkle";

/** One whitelisted scene layer (GL-ADR-037); x/y are the layer centre as a fraction of the host box. */
export type SceneLayer = {
  type: SceneLayerType;
  asset?: string;
  x: number;
  y: number;
  w?: number;
  h?: number;
  scale?: number;
  rotate?: number;
  opacity?: number;
  colors?: string[];
  blend?: Blend;
  anim?: LayerAnim;
  speed?: number;
  count?: number;
  angle?: number;
  softness?: number;
  z?: "front" | "back";
  flip?: boolean;
  motion?: Motion;
};

export type RenderSpec = {
  /** Main sprite ("" when the item is a scene only). */
  asset: string;
  colors?: string[];
  scale?: number;
  opacity?: number;
  /** Turn of the main animation, degrees (Designer Studio). */
  rotate?: number;
  /** Designer Studio placement (GL-ADR-035). */
  anchor?: "center" | "top" | "bottom" | "left" | "right";
  offset?: [number, number];
  /** Premium entrance (GL-ADR-036, LEGENDARY entrance items only). */
  shake?: "soft" | "strong";
  cinematic?: boolean;
  /** Entrance order: effect then avatar, avatar then effect, or both at once (default). */
  reveal?: "together" | "effect_first" | "avatar_first";
  /** Gap between the two parts of an ordered entrance, ms (0/absent = automatic). */
  reveal_ms?: number;
  /** SVGA gifts: [width, height] as fractions of the player (stretched freely). */
  box?: [number, number];
  /** Extra layers on the same surface (GL-ADR-037). */
  scene?: SceneLayer[];
  /** LEGENDARY Live gifts: the platform-wide announcement banner (Designer Studio). */
  banner?: GiftBanner;
};

/** [x, y, w, h]: top-left corner and size, fractions of the area (0..1). */
export type Rect = [number, number, number, number];

/**
 * Banner of a LEGENDARY gift's announcement: `box` places it on the player,
 * `text` places the running line inside it; `asset` is an uploaded SVGA /
 * WebM ("" = the default artwork); `font` scales the line (0.5..2).
 */
export type GiftBanner = { asset?: string; box: Rect; text: Rect; font?: number };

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
  /** List price (null or 0: free). */
  price?: Price | null;
  /** Price in Coins when priced (GL-ADR-057: bought with Coins through Commerce). */
  price_coins?: number | null;
  /** LAUNCH_GIFT (claim free) or PRICE (bought with Coins). */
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
