/** Pure shop helpers (node --test). */
import { SLOT_ORDER, type Catalog, type CatalogItem, type CatalogSet, type Loadout } from "@glitch/client/cosmetics/types";

export type Pack = { set: CatalogSet; items: CatalogItem[] };

/** A set's items in slot order. */
export function packItems(set: CatalogSet, items: CatalogItem[]): CatalogItem[] {
  const bySlug = new Map(items.map((i) => [i.slug, i]));
  return SLOT_ORDER.map((s) => set.slots[s]).flatMap((slug) => (slug && bySlug.has(slug) ? [bySlug.get(slug)!] : []));
}

/** Every pack with at least one published item, in catalog order. */
export function packsOf(c: Catalog): Pack[] {
  return c.sets.map((set) => ({ set, items: packItems(set, c.items) })).filter((p) => p.items.length > 0);
}

/** A loadout wearing these items over `base` (previews only). */
export function previewLoadout(base: Loadout | null | undefined, userId: string, items: CatalogItem[]): Loadout {
  const slots = { ...(base?.slots ?? {}) };
  for (const it of items) {
    const slot = it.slots[0];
    if (slot) slots[slot] = { item: it.slug, kind: it.kind, revision: it.revision, render: it.render };
  }
  return { user_id: userId, version: base?.version ?? 0, slots };
}

export const isPriced = (set: CatalogSet) => set.acquire?.type === "PRICE" && Boolean(set.price_coins);
