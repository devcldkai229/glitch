import { strict as assert } from "node:assert";
import { test } from "node:test";
import type { Catalog, CatalogItem, CatalogSet } from "@glitch/client/cosmetics/types";
import { isPriced, packItems, packsOf, previewLoadout } from "./shop-helpers.ts";

const item = (slug: string, slot: CatalogItem["slots"][number]): CatalogItem => ({
  slug,
  kind: "AVATAR_FRAME",
  collection: "c",
  rarity: "COMMON",
  name: { en: slug, vi: slug },
  status: "PUBLISHED",
  revision: 1,
  render: { asset: `pvfx/${slug}` },
  slots: [slot],
  acquire: { type: "LAUNCH_GIFT" },
});
const items = [item("aura", "avatar.aura"), item("frame", "avatar.frame"), item("plate", "nameplate.base")];
const set = (slug: string, slots: CatalogSet["slots"], extra: Partial<CatalogSet> = {}): CatalogSet => ({ slug, collection: "c", name: { en: slug, vi: slug }, slots, ...extra });

test("packItems follows slot order and skips unknown slugs", () => {
  const s = set("s", { "nameplate.base": "plate", "avatar.aura": "aura", "avatar.frame": "frame", "profile.frame": "missing" });
  assert.deepEqual(packItems(s, items).map((i) => i.slug), ["frame", "aura", "plate"]);
});

test("packsOf drops empty sets", () => {
  const c = { collections: [], items, sets: [set("a", { "avatar.frame": "frame" }), set("b", { "avatar.frame": "nope" })], slots: [] } as Catalog;
  assert.deepEqual(packsOf(c).map((p) => p.set.slug), ["a"]);
});

test("previewLoadout wears the items over the saved look", () => {
  const base = { user_id: "u", version: 3, slots: { "nameplate.base": { item: "old", kind: "K", revision: 1, render: { asset: "" } } } };
  const l = previewLoadout(base, "u", [items[1]!]);
  assert.equal(l.version, 3);
  assert.equal(l.slots["avatar.frame"]?.item, "frame");
  assert.equal(l.slots["nameplate.base"]?.item, "old");
  assert.equal(base.slots["avatar.frame" as "nameplate.base"], undefined); // the base is not changed
});

test("isPriced needs a Coin price", () => {
  assert.equal(isPriced(set("a", {}, { acquire: { type: "PRICE" }, price_coins: 500 })), true);
  assert.equal(isPriced(set("a", {}, { acquire: { type: "PRICE" }, price_coins: null })), false);
  assert.equal(isPriced(set("a", {}, { acquire: { type: "LAUNCH_GIFT" } })), false);
});
