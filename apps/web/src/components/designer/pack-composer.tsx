"use client";

import { useMemo, useRef, useState, type DragEvent, type PointerEvent as ReactPointerEvent, type RefObject } from "react";
import { FolderOpen, Hand, Layers, Loader2, Play, Plus, Save, Search, Trash2 } from "lucide-react";
import { toast } from "sonner";

import { UserAvatar } from "@/components/common/user-avatar";
import { DecoratedAvatar, Nameplate, ProfileDecor } from "@/components/cosmetics/decorations";
import type { Me } from "@/components/cosmetics/item-preview";
import { themeStyle, useBilingual } from "@/components/cosmetics/shop-view";
import { Sprite, useSheet } from "@/components/cosmetics/sprite";
import { errorMessage } from "@/components/designer/effects-tab";
import { AssetTile, Field, Select, StatusPill, prettyKey, useBundledAssets } from "@/components/designer/shared";
import { buttonVariants } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { useCatalog } from "@/hooks/cosmetics/use-cosmetics";
import { useLibrary, useSaveCollection, useSaveItem, useSavePack, type Workspace } from "@/hooks/cosmetics/use-designer";
import { useFormat, useT } from "@/i18n/provider";
import { slugify } from "@/lib/cosmetics/import-parse";
import { pivotTranslate, pixelScale, placement, type Anchor } from "@/lib/cosmetics/sprite-math";
import { previewTrigger } from "@/lib/cosmetics/triggers";
import { SLOT_ORDER, type Bilingual, type Equipped, type Loadout, type Price, type RenderSpec, type SlotKey } from "@/lib/cosmetics/types";
import { cn } from "@/lib/utils";

/**
 * Pack Composer (GL-ADR-035): build a whole profile look on a sample profile.
 * Drag an animation from the library onto the avatar, the card background or
 * edge, the name, a chat message or the entrance banner: it attaches to that
 * slot at the drop point. Select a layer to drag it by hand or fine-tune it,
 * then save every layer and the pack (with its price) in one go.
 */

type Rarity = "COMMON" | "RARE" | "EPIC" | "LEGENDARY";

type LayerState = {
  slot: SlotKey;
  render: RenderSpec;
  rarity: Rarity;
  name: Bilingual;
  /** Existing designer item this layer edits (absent: created on save). */
  itemSlug?: string;
  itemVersion?: number;
  itemSlot?: SlotKey;
  itemStatus?: string;
  /** A GLITCH catalog item used as is (saved by reference; edits fork a designer copy). */
  catalogSlug?: string;
  touched?: boolean;
};

type Zone = "avatar" | "profile.effect" | "profile.frame" | "nameplate.base" | "message.first" | "community.entrance";

const KIND: Record<SlotKey, string> = {
  "avatar.frame": "AVATAR_DECORATION",
  "avatar.aura": "AVATAR_DECORATION",
  "nameplate.base": "NAMEPLATE",
  "profile.frame": "PROFILE_FRAME",
  "profile.effect": "PROFILE_EFFECT",
  "community.entrance": "COMMUNITY_ENTRANCE",
  "message.first": "FIRST_MESSAGE_EFFECT",
};
const DIGITS: Record<Price["currency"], number> = { USD: 2, VND: 0 };
const MOVABLE: SlotKey[] = ["avatar.frame", "avatar.aura", "profile.effect", "community.entrance", "message.first"];
const ANCHORS: Anchor[] = ["center", "top", "bottom", "left", "right"];
const DRAG_TYPE = "application/x-glitch-asset";
const EDGE_PX = 16;

/** Short English slot names for default item names (the Vietnamese ones come from the dictionary). */
const SLOT_EN: Record<SlotKey, string> = {
  "avatar.frame": "Frame",
  "avatar.aura": "Aura",
  "nameplate.base": "Nameplate",
  "profile.frame": "Card frame",
  "profile.effect": "Profile effect",
  "community.entrance": "Entrance",
  "message.first": "First message",
};

const defaultAnchor = (slot: SlotKey): Anchor => (slot === "profile.effect" ? "bottom" : "center");
const round2 = (v: number) => Math.round(Math.max(-0.5, Math.min(0.5, v)) * 100) / 100;

/** Library rail: drag a tile onto the profile, or pick it then click a zone. */
function AssetRail({ armed, onArm }: { armed: string | null; onArm: (key: string | null) => void }) {
  const t = useT();
  const [q, setQ] = useState("");
  const [source, setSource] = useState<"uploads" | "bundled">("uploads");
  const lib = useLibrary(q.trim(), "", source === "uploads");
  const bundled = useBundledAssets();
  const uploads = lib.data?.pages.flatMap((p) => p.items) ?? [];
  const list =
    source === "uploads"
      ? uploads.map((a) => ({ key: a.key, label: a.name, sub: a.family }))
      : bundled.filter((k) => !q.trim() || k.includes(q.trim().toLowerCase())).map((k) => ({ key: k, label: prettyKey(k), sub: "GLITCH" }));
  return (
    <aside className="flex min-h-0 flex-col gap-2" aria-label={t("designer.composer.library")}>
      <div role="radiogroup" aria-label={t("designer.picker.source")} className="flex gap-1 rounded-lg bg-glitch-surface p-1 ring-1 ring-glitch-border">
        {(["uploads", "bundled"] as const).map((s) => (
          <button
            key={s}
            type="button"
            role="radio"
            aria-checked={source === s}
            onClick={() => setSource(s)}
            className={cn("flex-1 rounded-md px-2 py-1 text-xs font-medium", source === s ? "bg-glitch-accent text-glitch-bg" : "text-glitch-muted hover:text-glitch-text")}
          >
            {t(`designer.picker.${s}`)}
          </button>
        ))}
      </div>
      <div className="relative">
        <Search className="pointer-events-none absolute top-1/2 left-2.5 size-4 -translate-y-1/2 text-glitch-muted" aria-hidden />
        <Input value={q} onChange={(e) => setQ(e.target.value)} placeholder={t("designer.library.search")} className="pl-8" aria-label={t("designer.library.search")} />
      </div>
      <p className="flex items-center gap-1.5 text-[11px] text-glitch-muted">
        <Hand className="size-3.5" aria-hidden /> {t("designer.composer.dragHint")}
      </p>
      <ul className="grid min-h-0 flex-1 grid-cols-2 content-start gap-2 overflow-y-auto pr-1 lg:max-h-[calc(100vh-260px)]">
        {list.map((a) => (
          <li
            key={a.key}
            draggable
            onDragStart={(e) => {
              e.dataTransfer.setData(DRAG_TYPE, a.key);
              e.dataTransfer.setData("text/plain", a.key);
              e.dataTransfer.effectAllowed = "copy";
            }}
            className="cursor-grab active:cursor-grabbing"
          >
            <AssetTile assetKey={a.key} label={a.label} sub={a.sub} selected={armed === a.key} onPick={() => onArm(armed === a.key ? null : a.key)} />
          </li>
        ))}
      </ul>
      {source === "uploads" && lib.hasNextPage ? (
        <button type="button" onClick={() => void lib.fetchNextPage()} className="text-xs font-medium text-glitch-accent hover:underline">
          {t("designer.library.more")}
        </button>
      ) : null}
    </aside>
  );
}

/** The entrance banner as it plays in a community, with the burst landing on the avatar. */
function EntrancePreview({ layer, me, hostRef }: { layer?: LayerState; me: Me; hostRef: RefObject<HTMLSpanElement | null> }) {
  const t = useT();
  const sheet = useSheet(layer?.render.asset);
  const [a, b] = layer?.render.colors?.length ? layer.render.colors : ["#818cf8", "#22d3ee"];
  const scale = sheet ? pixelScale(sheet, 112 * (layer?.render.scale ?? 1)) : 1;
  const at = placement(layer?.render.anchor, layer?.render.offset);
  return (
    <div
      className="relative flex items-center gap-3 rounded-2xl py-2.5 pr-5 pl-3 ring-1 ring-white/15"
      style={{ background: `linear-gradient(120deg, color-mix(in oklab, ${a} 35%, #0b0d10), color-mix(in oklab, ${b ?? a} 25%, #0b0d10))` }}
    >
      <span ref={hostRef} className="relative grid size-11 place-items-center">
        <UserAvatar name={me.name} dicebearSeed={me.seed} size="md" />
        {layer && sheet ? (
          <span className="pointer-events-none absolute z-10" style={{ left: `${at.left}%`, top: `${at.top}%`, transform: pivotTranslate(sheet, scale) }} aria-hidden>
            <Sprite asset={layer.render.asset} mode="loop" scale={scale} opacity={layer.render.opacity} />
          </span>
        ) : null}
      </span>
      <span className="text-sm text-white">
        <span className="font-semibold">{me.name}</span> {t("cosmetics.fx.arrived")}
      </span>
    </div>
  );
}

/** A chat message with the first-message burst at the start of the text. */
function MessagePreview({ layer, look, me, hostRef }: { layer?: LayerState; look: Loadout; me: Me; hostRef: RefObject<HTMLDivElement | null> }) {
  const t = useT();
  const sheet = useSheet(layer?.render.asset);
  const scale = sheet ? pixelScale(sheet, 150 * (layer?.render.scale ?? 1)) : 1;
  const size = sheet ? Math.max(sheet.w, sheet.h) * scale : 0;
  const [dx, dy] = layer?.render.offset ?? [0, 0];
  return (
    <div ref={hostRef} className="relative flex gap-3 rounded-xl bg-glitch-bg/70 p-3 ring-1 ring-glitch-border">
      <DecoratedAvatar loadout={look} size={40}>
        <UserAvatar name={me.name} dicebearSeed={me.seed} size="md" />
      </DecoratedAvatar>
      <div className="min-w-0">
        <p className="text-sm font-semibold text-glitch-text">
          {me.name} <span className="ml-1 text-[11px] font-normal text-glitch-muted">10:17</span>
        </p>
        <p className="text-sm text-glitch-text/85">{t("designer.composer.sampleMessage")}</p>
      </div>
      {layer && sheet ? (
        <span
          className="pointer-events-none absolute z-20"
          style={{ left: 72 + dx * size, top: `calc(50% + ${dy * size}px)`, transform: "translate(-50%, -50%)" }}
          aria-hidden
        >
          <Sprite asset={layer.render.asset} mode="loop" scale={scale} opacity={layer.render.opacity} />
        </span>
      ) : null}
    </div>
  );
}

export function PackComposer({ ws, me }: { ws: Workspace; me: Me }) {
  const t = useT();
  const name = useBilingual();
  const fmt = useFormat();
  const catalog = useCatalog();
  const saveItem = useSaveItem();
  const saveSet = useSavePack();
  const saveCollection = useSaveCollection();

  const [layers, setLayers] = useState<Partial<Record<SlotKey, LayerState>>>({});
  const [selected, setSelected] = useState<SlotKey | null>(null);
  const [armed, setArmed] = useState<string | null>(null);
  const [hoverZone, setHoverZone] = useState<Zone | null>(null);
  const [packSlug, setPackSlug] = useState<string | undefined>();
  const [packVersion, setPackVersion] = useState(0);
  const [packName, setPackName] = useState<Bilingual>({ en: "", vi: "" });
  const [packDesc, setPackDesc] = useState<Bilingual>({ en: "", vi: "" });
  const [collection, setCollection] = useState<string>(ws.collections.find((c) => c.status !== "RETIRED")?.slug ?? "");
  const [newCollection, setNewCollection] = useState(false);
  const [amount, setAmount] = useState("");
  const [currency, setCurrency] = useState<Price["currency"]>("USD");
  const [saving, setSaving] = useState<string | null>(null);

  // One ref per drop zone (read only in event handlers).
  const cardRef = useRef<HTMLDivElement | null>(null);
  const avatarRef = useRef<HTMLDivElement | null>(null);
  const plateRef = useRef<HTMLDivElement | null>(null);
  const messageRef = useRef<HTMLDivElement | null>(null);
  const entranceRef = useRef<HTMLSpanElement | null>(null);
  const entranceZoneRef = useRef<HTMLDivElement | null>(null);
  const dragging = useRef(false);

  const col = ws.collections.find((c) => c.slug === collection);
  const colors = col?.colors?.length ? col.colors : ["#818cf8", "#22d3ee"];
  const look: Loadout = useMemo(
    () => ({
      user_id: "composer",
      version: 0,
      slots: Object.fromEntries(
        Object.values(layers).map((l) => [l!.slot, { item: "draft", kind: KIND[l!.slot], revision: 1, render: l!.render } satisfies Equipped]),
      ),
    }),
    [layers],
  );
  const sel = selected ? layers[selected] : undefined;
  const filled = Object.keys(layers).length;
  const free = !amount.trim() || Number(amount.replace(",", ".")) === 0;
  const parsed = Number(amount.replace(",", "."));
  const priceOk = free || (Number.isFinite(parsed) && parsed > 0 && parsed <= 1_000_000);
  const price: Price | null = free || !priceOk ? null : { amount_minor: Math.round(parsed * 10 ** DIGITS[currency]), currency };
  const canSave =
    !saving && filled >= 2 && Boolean(layers["community.entrance"]) && priceOk && packName.en.trim() !== "" && packName.vi.trim() !== "" && (Boolean(collection) || newCollection);

  /* ---- geometry ---------------------------------------------------------- */

  /** Which zone a viewport point falls in (avatar and name win over the card behind them). */
  const zoneAt = (x: number, y: number): Zone | null => {
    const inside = (el?: HTMLElement | null, pad = 0) => {
      if (!el) return false;
      const r = el.getBoundingClientRect();
      return x >= r.left - pad && x <= r.right + pad && y >= r.top - pad && y <= r.bottom + pad;
    };
    if (inside(avatarRef.current, 6)) return "avatar";
    if (inside(plateRef.current)) return "nameplate.base";
    if (inside(entranceZoneRef.current)) return "community.entrance";
    if (inside(messageRef.current)) return "message.first";
    if (inside(cardRef.current)) {
      const r = cardRef.current!.getBoundingClientRect();
      const edge = x - r.left < EDGE_PX || r.right - x < EDGE_PX || y - r.top < EDGE_PX || r.bottom - y < EDGE_PX;
      return edge ? "profile.frame" : "profile.effect";
    }
    return null;
  };

  const zoneSlot = (z: Zone): SlotKey => {
    if (z !== "avatar") return z;
    // Avatar: the frame first; a second drop fills the aura.
    if (layers["avatar.frame"] && !layers["avatar.aura"]) return "avatar.aura";
    return "avatar.frame";
  };

  /** Offset for a slot from a viewport point (matches how each surface renders the offset). */
  const offsetAt = (slot: SlotKey, x: number, y: number, render: RenderSpec): [number, number] | undefined => {
    if (!MOVABLE.includes(slot)) return undefined;
    if (slot === "message.first") {
      const el = messageRef.current;
      if (!el) return undefined;
      const r = el.getBoundingClientRect();
      const size = 150 * (render.scale ?? 1);
      return [round2((x - (r.left + 72)) / size), round2((y - (r.top + r.height / 2)) / size)];
    }
    const host = slot === "avatar.frame" || slot === "avatar.aura" ? avatarRef.current : slot === "profile.effect" ? cardRef.current : entranceRef.current;
    if (!host) return undefined;
    const r = host.getBoundingClientRect();
    const base = placement(render.anchor ?? defaultAnchor(slot), [0, 0]);
    return [round2((x - r.left) / r.width - base.left / 100), round2((y - r.top) / r.height - base.top / 100)];
  };

  /* ---- layer edits ---------------------------------------------------------- */

  const attach = (asset: string, zone: Zone, x?: number, y?: number) => {
    const slot = zoneSlot(zone);
    setLayers((prev) => {
      const old = prev[slot];
      const render: RenderSpec = { scale: 1, opacity: 1, ...(old?.render ?? {}), asset, colors: old?.render.colors ?? colors };
      if (x !== undefined && y !== undefined) {
        const off = offsetAt(slot, x, y, render);
        if (off) render.offset = off;
      }
      const label = asset.startsWith("pvfx/") ? prettyKey(asset).split(" · ")[0] : (packName.en || t(`cosmetics.slot.${slot}`));
      return {
        ...prev,
        [slot]: {
          ...(old ?? {}),
          slot,
          render,
          rarity: old?.rarity ?? (slot === "community.entrance" ? "LEGENDARY" : "EPIC"),
          name: old?.name ?? { en: `${packName.en || label} · ${SLOT_EN[slot]}`, vi: `${packName.vi || label} · ${t(`cosmetics.slot.${slot}`)}` },
          catalogSlug: undefined,
          touched: true,
        },
      };
    });
    setSelected(slot);
    setArmed(null);
  };

  const patch = (slot: SlotKey, p: Partial<LayerState>, render?: Partial<RenderSpec>) =>
    setLayers((prev) => {
      const l = prev[slot];
      if (!l) return prev;
      return { ...prev, [slot]: { ...l, ...p, render: { ...l.render, ...(render ?? {}) }, catalogSlug: undefined, touched: true } };
    });

  const moveSlot = (from: SlotKey, to: SlotKey) =>
    setLayers((prev) => {
      const l = prev[from];
      if (!l || prev[to]) return prev;
      const next = { ...prev };
      delete next[from];
      next[to] = { ...l, slot: to, touched: true };
      return next;
    });

  const remove = (slot: SlotKey) =>
    setLayers((prev) => {
      const next = { ...prev };
      delete next[slot];
      return next;
    });

  /* ---- stage events --------------------------------------------------------- */

  const onDragOver = (e: DragEvent) => {
    if (![...e.dataTransfer.types].includes(DRAG_TYPE)) return;
    e.preventDefault();
    e.dataTransfer.dropEffect = "copy";
    setHoverZone(zoneAt(e.clientX, e.clientY));
  };
  const onDrop = (e: DragEvent) => {
    const asset = e.dataTransfer.getData(DRAG_TYPE);
    setHoverZone(null);
    if (!asset) return;
    e.preventDefault();
    const z = zoneAt(e.clientX, e.clientY);
    if (z) attach(asset, z, e.clientX, e.clientY);
    else toast.message(t("designer.composer.dropOutside"));
  };
  const onPointerDown = (e: ReactPointerEvent) => {
    const z = zoneAt(e.clientX, e.clientY);
    if (armed && z) {
      attach(armed, z, e.clientX, e.clientY);
      return;
    }
    if (!z) return;
    const slot = z === "avatar" ? (selected === "avatar.aura" && layers["avatar.aura"] ? "avatar.aura" : layers["avatar.frame"] ? "avatar.frame" : "avatar.aura") : z;
    if (!layers[slot]) return;
    setSelected(slot);
    if (!MOVABLE.includes(slot)) return;
    dragging.current = true;
    (e.currentTarget as HTMLElement).setPointerCapture(e.pointerId);
    const off = offsetAt(slot, e.clientX, e.clientY, layers[slot]!.render);
    if (off) patch(slot, {}, { offset: off });
  };
  const onPointerMove = (e: ReactPointerEvent) => {
    if (!dragging.current || !selected) return;
    const l = layers[selected];
    if (!l) return;
    const off = offsetAt(selected, e.clientX, e.clientY, l.render);
    if (off) patch(selected, {}, { offset: off });
  };
  const onPointerUp = () => {
    dragging.current = false;
  };

  /* ---- load and save ---------------------------------------------------------- */

  const openPack = (slug: string) => {
    const set = ws.sets.find((s) => s.slug === slug);
    if (!set) return;
    const next: Partial<Record<SlotKey, LayerState>> = {};
    for (const [slot, itemSlug] of Object.entries(set.slots) as [SlotKey, string][]) {
      const di = ws.items.find((i) => i.slug === itemSlug);
      if (di) {
        next[slot] = {
          slot,
          render: { scale: 1, opacity: 1, ...di.render },
          rarity: di.rarity,
          name: di.name,
          itemSlug: di.slug,
          itemVersion: di.version,
          itemSlot: di.slots[0],
          itemStatus: di.status,
        };
        continue;
      }
      const ci = catalog.data?.items.find((i) => i.slug === itemSlug);
      if (ci) next[slot] = { slot, render: ci.render, rarity: ci.rarity, name: ci.name, catalogSlug: ci.slug };
    }
    setLayers(next);
    setPackSlug(set.slug);
    setPackVersion(set.version);
    setPackName(set.name);
    setPackDesc(set.description);
    setCollection(set.collection);
    setNewCollection(false);
    setAmount(set.price && set.price.amount_minor > 0 ? String(set.price.amount_minor / 10 ** DIGITS[set.price.currency]) : "");
    setCurrency(set.price?.currency ?? "USD");
    setSelected(null);
  };

  const startNew = () => {
    setLayers({});
    setPackSlug(undefined);
    setPackVersion(0);
    setPackName({ en: "", vi: "" });
    setPackDesc({ en: "", vi: "" });
    setAmount("");
    setSelected(null);
  };

  const save = async () => {
    try {
      let colSlug = collection;
      if (newCollection || !colSlug) {
        setSaving(t("designer.composer.savingCollection"));
        const c = await saveCollection.mutateAsync({
          theme: slugify(packName.en),
          name: packName,
          description: packDesc,
          colors: (layers["community.entrance"]?.render.colors ?? colors).slice(0, 2),
          expected_version: 0,
        });
        colSlug = c.slug;
        setCollection(c.slug);
        setNewCollection(false);
      }
      const slots: Partial<Record<SlotKey, string>> = {};
      const entries = Object.values(layers) as LayerState[];
      for (const [i, l] of entries.entries()) {
        setSaving(t("designer.composer.savingLayer", { n: i + 1, total: entries.length }));
        if (l.catalogSlug && !l.touched) {
          slots[l.slot] = l.catalogSlug; // GLITCH item used as is
          continue;
        }
        const premium = l.slot === "community.entrance" && l.rarity === "LEGENDARY";
        const render: RenderSpec = {
          ...l.render,
          offset: l.render.offset && (l.render.offset[0] || l.render.offset[1]) ? l.render.offset : undefined,
          scale: l.render.scale === 1 ? undefined : l.render.scale,
          opacity: l.render.opacity === 1 ? undefined : l.render.opacity,
          shake: premium ? l.render.shake : undefined,
          cinematic: premium ? l.render.cinematic : undefined,
        };
        // A published item keeps its slot: moving it to another slot makes a new item.
        const reuse = l.itemSlug && (l.itemStatus === "DRAFT" || l.itemSlot === l.slot);
        const it = await saveItem.mutateAsync({
          slug: reuse ? l.itemSlug : undefined,
          slot: l.slot,
          collection: colSlug,
          rarity: l.rarity,
          name: { en: l.name.en.trim() || `${packName.en} · ${l.slot}`, vi: l.name.vi.trim() || `${packName.vi} · ${l.slot}` },
          render,
          expected_version: reuse ? (l.itemVersion ?? 0) : 0,
        });
        slots[l.slot] = it.slug;
        setLayers((prev) => ({ ...prev, [l.slot]: { ...l, itemSlug: it.slug, itemVersion: it.version, itemSlot: l.slot, itemStatus: it.status, touched: false } }));
      }
      setSaving(t("designer.composer.savingPack"));
      const set = await saveSet.mutateAsync({
        slug: packSlug,
        collection: colSlug,
        name: packName,
        description: packDesc,
        slots,
        price,
        expected_version: packVersion,
      });
      setPackSlug(set.slug);
      setPackVersion(set.version);
      toast.success(t("designer.composer.saved"));
    } catch (e) {
      toast.error(errorMessage(t, e));
    } finally {
      setSaving(null);
    }
  };

  /* ---- render ------------------------------------------------------------------ */

  const zoneLabel = (z: Zone) => t(`designer.composer.zone.${z === "avatar" ? (zoneSlot("avatar") === "avatar.aura" ? "aura" : "avatar") : z}`);
  const ring = (z: Zone) => cn("rounded-2xl transition", hoverZone === z && "outline-2 outline-offset-4 outline-dashed outline-glitch-accent");
  const packs = ws.sets.filter((s) => s.status !== "RETIRED");

  return (
    <div className="grid gap-5 xl:grid-cols-[260px_minmax(0,1fr)_340px]">
      <AssetRail armed={armed} onArm={setArmed} />

      <section aria-label={t("designer.composer.stage")} className="min-w-0 space-y-3">
        <div className="flex flex-wrap items-center gap-2">
          <Select
            value=""
            onChange={(e) => e.target.value && openPack(e.target.value)}
            className="w-64"
            aria-label={t("designer.composer.open")}
          >
            <option value="">{t("designer.composer.open")}</option>
            {packs.map((s) => (
              <option key={s.slug} value={s.slug}>
                {name(s.name)}
              </option>
            ))}
          </Select>
          <button type="button" onClick={startNew} className={cn(buttonVariants({ size: "sm", variant: "outline" }), "gap-1")}>
            <Plus className="size-4" aria-hidden /> {t("designer.composer.new")}
          </button>
          {armed ? <span className="rounded-full bg-glitch-accent/15 px-2.5 py-1 text-xs text-glitch-accent">{t("designer.composer.armed")}</span> : null}
          {packSlug ? <span className="text-xs text-glitch-muted">{t("designer.composer.editing", { name: name(packName) })}</span> : null}
        </div>

        <div
          onDragOver={onDragOver}
          onDragLeave={() => setHoverZone(null)}
          onDrop={onDrop}
          onPointerDown={onPointerDown}
          onPointerMove={onPointerMove}
          onPointerUp={onPointerUp}
          className={cn("relative grid touch-none place-items-center gap-6 overflow-hidden rounded-3xl p-6 ring-1 ring-glitch-border select-none sm:p-10", armed && "cursor-crosshair")}
          style={themeStyle(colors)}
        >
          {hoverZone ? (
            <span className="pointer-events-none absolute top-3 left-1/2 z-50 -translate-x-1/2 rounded-full bg-glitch-bg/90 px-3 py-1 text-xs font-semibold text-glitch-text ring-1 ring-glitch-accent">
              {t("designer.composer.dropOn", { zone: zoneLabel(hoverZone) })}
            </span>
          ) : null}

          <div className="grid w-full max-w-3xl gap-6 lg:grid-cols-[minmax(0,1fr)_300px] lg:items-start">
            {/* Profile card: background → profile effect, edge → profile frame. */}
            <div ref={cardRef} className={ring(hoverZone === "profile.frame" ? "profile.frame" : "profile.effect")}>
              <ProfileDecor loadout={look} loop className="w-full">
                <div className="h-32 bg-linear-to-br from-glitch-accent/30 via-glitch-surface-2 to-glitch-surface" />
                <div className="-mt-14 px-6 pb-6">
                  <div ref={avatarRef} className={cn("inline-flex", ring("avatar"))}>
                    <DecoratedAvatar loadout={look} size={96} animate="always">
                      <UserAvatar name={me.name} dicebearSeed={me.seed} size="xl" className="rounded-full ring-[6px] ring-glitch-surface" />
                    </DecoratedAvatar>
                  </div>
                  <div ref={plateRef} className={cn("mt-3", ring("nameplate.base"))}>
                    <Nameplate loadout={look} animate="always" className="-mx-2 px-2 py-1.5">
                      <p className="font-display text-2xl font-bold text-glitch-text">{me.name}</p>
                      <p className="text-sm text-glitch-muted">@{slugify(me.name).replace(/-/g, "_")}</p>
                    </Nameplate>
                  </div>
                  <p className="mt-4 text-sm text-glitch-muted">{t("designer.composer.bio")}</p>
                </div>
              </ProfileDecor>
            </div>

            <div className="space-y-4">
              <div className={ring("message.first")}>
                <p className="mb-1.5 text-[11px] font-semibold tracking-wide text-glitch-muted uppercase">{t("designer.composer.zone.message.first")}</p>
                <MessagePreview layer={layers["message.first"]} look={look} me={me} hostRef={messageRef} />
              </div>
              <div ref={entranceZoneRef} className={ring("community.entrance")}>
                <p className="mb-1.5 text-[11px] font-semibold tracking-wide text-glitch-muted uppercase">{t("designer.composer.zone.community.entrance")}</p>
                <EntrancePreview layer={layers["community.entrance"]} me={me} hostRef={entranceRef} />
              </div>
              <p className="text-xs text-glitch-muted">{t("designer.composer.stageHint")}</p>
            </div>
          </div>
        </div>
      </section>

      <aside className="space-y-4" aria-label={t("designer.composer.inspector")}>
        <div className="space-y-3 rounded-2xl bg-glitch-surface p-4 ring-1 ring-glitch-border">
          <h3 className="flex items-center gap-2 font-display text-lg font-semibold text-glitch-text">
            <FolderOpen className="size-4" aria-hidden /> {t("designer.composer.packTitle")}
          </h3>
          <div className="grid grid-cols-2 gap-2">
            <Field label={t("designer.nameEn")} htmlFor="cp-en">
              <Input id="cp-en" value={packName.en} maxLength={80} onChange={(e) => setPackName({ ...packName, en: e.target.value })} />
            </Field>
            <Field label={t("designer.nameVi")} htmlFor="cp-vi">
              <Input id="cp-vi" value={packName.vi} maxLength={80} onChange={(e) => setPackName({ ...packName, vi: e.target.value })} />
            </Field>
          </div>
          <Field label={t("designer.descVi")} htmlFor="cp-dvi">
            <Input id="cp-dvi" value={packDesc.vi} maxLength={280} onChange={(e) => setPackDesc({ en: packDesc.en || e.target.value, vi: e.target.value })} />
          </Field>
          <Field label={t("designer.effect.collection")} htmlFor="cp-col">
            <Select
              id="cp-col"
              value={newCollection ? "__new" : collection}
              onChange={(e) => {
                if (e.target.value === "__new") setNewCollection(true);
                else {
                  setNewCollection(false);
                  setCollection(e.target.value);
                }
              }}
            >
              {ws.collections
                .filter((c) => c.status !== "RETIRED")
                .map((c) => (
                  <option key={c.slug} value={c.slug}>
                    {name(c.name)}
                  </option>
                ))}
              <option value="__new">{t("designer.composer.newCollection")}</option>
            </Select>
          </Field>
          <div className="grid grid-cols-[1fr_100px] gap-2">
            <Field label={t("designer.pack.price")} htmlFor="cp-amount" hint={price ? t("designer.pack.listed", { price: fmt.money(price.amount_minor, price.currency) }) : t("designer.pack.freeHint")}>
              <Input id="cp-amount" inputMode="decimal" value={amount} placeholder="0" onChange={(e) => setAmount(e.target.value)} aria-invalid={!priceOk} />
            </Field>
            <Field label={t("designer.pack.currency")} htmlFor="cp-cur">
              <Select id="cp-cur" value={currency} onChange={(e) => setCurrency(e.target.value as Price["currency"])}>
                <option value="USD">USD</option>
                <option value="VND">VND</option>
              </Select>
            </Field>
          </div>
        </div>

        <div className="space-y-2 rounded-2xl bg-glitch-surface p-4 ring-1 ring-glitch-border">
          <h3 className="flex items-center gap-2 text-sm font-semibold text-glitch-text">
            <Layers className="size-4" aria-hidden /> {t("designer.composer.layers", { n: filled })}
          </h3>
          <ul className="space-y-1">
            {SLOT_ORDER.map((slot) => {
              const l = layers[slot];
              return (
                <li key={slot}>
                  <div
                    className={cn(
                      "flex items-center gap-2 rounded-lg px-2 py-1.5 text-sm ring-1",
                      selected === slot ? "bg-glitch-accent/10 ring-glitch-accent" : "ring-transparent hover:bg-glitch-bg/50",
                    )}
                  >
                    <button type="button" disabled={!l} onClick={() => setSelected(slot)} className="flex min-w-0 flex-1 items-center gap-2 text-left disabled:cursor-default">
                      <span className={cn("size-2 shrink-0 rounded-full", l ? "bg-glitch-success" : slot === "community.entrance" ? "bg-amber-400" : "bg-glitch-border")} aria-hidden />
                      <span className={cn("truncate", l ? "text-glitch-text" : "text-glitch-muted")}>{t(`cosmetics.slot.${slot}`)}</span>
                      {l?.itemStatus ? <StatusPill status={l.itemStatus} /> : null}
                    </button>
                    {l ? (
                      <button type="button" onClick={() => remove(slot)} aria-label={t("designer.composer.remove", { slot: t(`cosmetics.slot.${slot}`) })} className="text-glitch-muted hover:text-glitch-danger">
                        <Trash2 className="size-3.5" aria-hidden />
                      </button>
                    ) : null}
                  </div>
                </li>
              );
            })}
          </ul>
          {!layers["community.entrance"] ? <p className="text-xs text-amber-200">{t("designer.pack.needsEntrance")}</p> : null}
        </div>

        {sel && selected ? (
          <div className="space-y-3 rounded-2xl bg-glitch-surface p-4 ring-1 ring-glitch-border">
            <h3 className="text-sm font-semibold text-glitch-text">{t("designer.composer.layerTitle", { slot: t(`cosmetics.slot.${selected}`) })}</h3>
            {selected === "avatar.frame" || selected === "avatar.aura" ? (
              <div role="radiogroup" aria-label={t("designer.composer.attachAs")} className="flex gap-1">
                {(["avatar.frame", "avatar.aura"] as const).map((s) => (
                  <button
                    key={s}
                    type="button"
                    role="radio"
                    aria-checked={selected === s}
                    disabled={selected !== s && Boolean(layers[s])}
                    onClick={() => {
                      moveSlot(selected, s);
                      setSelected(s);
                    }}
                    className={cn("flex-1 rounded-md px-2 py-1 text-xs ring-1 disabled:opacity-40", selected === s ? "bg-glitch-accent text-glitch-bg ring-glitch-accent" : "text-glitch-muted ring-glitch-border")}
                  >
                    {t(`cosmetics.slot.${s}`)}
                  </button>
                ))}
              </div>
            ) : null}
            <div className="grid grid-cols-2 gap-2">
              <Field label={t("designer.nameEn")} htmlFor="ly-en">
                <Input id="ly-en" value={sel.name.en} maxLength={80} onChange={(e) => patch(selected, { name: { ...sel.name, en: e.target.value } })} />
              </Field>
              <Field label={t("designer.nameVi")} htmlFor="ly-vi">
                <Input id="ly-vi" value={sel.name.vi} maxLength={80} onChange={(e) => patch(selected, { name: { ...sel.name, vi: e.target.value } })} />
              </Field>
            </div>
            <Field label={t("designer.effect.rarity")} htmlFor="ly-rar">
              <Select id="ly-rar" value={sel.rarity} onChange={(e) => patch(selected, { rarity: e.target.value as Rarity })}>
                {(["COMMON", "RARE", "EPIC", "LEGENDARY"] as const).map((r) => (
                  <option key={r} value={r}>
                    {t(`cosmetics.rarity.${r}`)}
                  </option>
                ))}
              </Select>
            </Field>
            {MOVABLE.includes(selected) ? (
              <>
                <div role="radiogroup" aria-label={t("designer.effect.anchor")} className="flex flex-wrap gap-1">
                  {ANCHORS.map((a) => (
                    <button
                      key={a}
                      type="button"
                      role="radio"
                      aria-checked={(sel.render.anchor ?? defaultAnchor(selected)) === a}
                      onClick={() => patch(selected, {}, { anchor: a, offset: undefined })}
                      className={cn(
                        "rounded-md px-2 py-0.5 text-xs ring-1",
                        (sel.render.anchor ?? defaultAnchor(selected)) === a ? "bg-glitch-accent text-glitch-bg ring-glitch-accent" : "text-glitch-muted ring-glitch-border",
                      )}
                    >
                      {t(`designer.anchor.${a}`)}
                    </button>
                  ))}
                </div>
                {(["x", "y"] as const).map((axis, i) => (
                  <Slider
                    key={axis}
                    label={t(`designer.effect.offset${axis.toUpperCase()}`)}
                    min={-0.5}
                    max={0.5}
                    step={0.01}
                    value={(sel.render.offset ?? [0, 0])[i]!}
                    shown={`${Math.round((sel.render.offset ?? [0, 0])[i]! * 100)}%`}
                    onChange={(v) => {
                      const next: [number, number] = [...(sel.render.offset ?? [0, 0])];
                      next[i] = v;
                      patch(selected, {}, { offset: next });
                    }}
                  />
                ))}
              </>
            ) : (
              <p className="text-xs text-glitch-muted">{t("designer.effect.fixedHint")}</p>
            )}
            <Slider label={t("designer.effect.scale")} min={0.25} max={4} step={0.05} value={sel.render.scale ?? 1} shown={`${(sel.render.scale ?? 1).toFixed(2)}×`} onChange={(v) => patch(selected, {}, { scale: v })} />
            <Slider label={t("designer.effect.opacity")} min={0.1} max={1} step={0.05} value={sel.render.opacity ?? 1} shown={`${Math.round((sel.render.opacity ?? 1) * 100)}%`} onChange={(v) => patch(selected, {}, { opacity: v })} />
            <div className="flex items-center gap-2">
              {[0, 1].map((i) => (
                <input
                  key={i}
                  type="color"
                  aria-label={t("designer.effect.color", { n: i + 1 })}
                  value={sel.render.colors?.[i] ?? colors[i] ?? "#22d3ee"}
                  onChange={(e) => {
                    const next = [...(sel.render.colors ?? colors)];
                    next[i] = e.target.value.toLowerCase();
                    patch(selected, {}, { colors: next.slice(0, 2) });
                  }}
                  className="h-8 w-12 cursor-pointer rounded-md border border-glitch-border bg-transparent"
                />
              ))}
              <span className="text-[11px] text-glitch-muted">{t("designer.effect.colors")}</span>
            </div>
            {selected === "community.entrance" ? (
              <fieldset className="space-y-2 rounded-xl bg-glitch-bg/40 p-3 ring-1 ring-amber-400/30">
                <legend className="px-1 text-xs font-semibold text-amber-200">{t("designer.effect.premium")}</legend>
                <div className="flex flex-wrap gap-1">
                  {(["", "soft", "strong"] as const).map((v) => (
                    <button
                      key={v || "none"}
                      type="button"
                      disabled={sel.rarity !== "LEGENDARY"}
                      aria-pressed={(sel.render.shake ?? "") === v}
                      onClick={() => patch(selected, {}, { shake: v || undefined })}
                      className={cn("rounded-md px-2 py-0.5 text-xs ring-1 disabled:opacity-40", (sel.render.shake ?? "") === v ? "bg-amber-400 text-glitch-bg ring-amber-400" : "text-glitch-muted ring-glitch-border")}
                    >
                      {t(`designer.effect.shake_${v || "none"}`)}
                    </button>
                  ))}
                </div>
                <label className="flex items-center gap-2 text-xs text-glitch-text">
                  <input type="checkbox" disabled={sel.rarity !== "LEGENDARY"} checked={Boolean(sel.render.cinematic)} onChange={(e) => patch(selected, {}, { cinematic: e.target.checked || undefined })} className="size-4 accent-amber-400" />
                  {t("designer.effect.cinematic")}
                </label>
                <button
                  type="button"
                  onClick={() =>
                    previewTrigger({ kind: "entrance", user_id: me.id, community_id: "preview", render: sel.rarity === "LEGENDARY" ? sel.render : { ...sel.render, shake: undefined, cinematic: undefined }, preview_name: me.name, preview_seed: me.seed })
                  }
                  className={cn(buttonVariants({ size: "sm", variant: "outline" }), "gap-1.5")}
                >
                  <Play className="size-3.5" aria-hidden /> {t("designer.effect.playIntro")}
                </button>
              </fieldset>
            ) : null}
          </div>
        ) : (
          <p className="rounded-2xl bg-glitch-surface p-4 text-sm text-glitch-muted ring-1 ring-glitch-border">{t("designer.composer.selectHint")}</p>
        )}

        <button type="button" disabled={!canSave} onClick={() => void save()} className={cn(buttonVariants(), "w-full gap-1.5 bg-glitch-accent text-glitch-bg hover:bg-glitch-accent/90")}>
          {saving ? <Loader2 className="size-4 animate-spin" aria-hidden /> : <Save className="size-4" aria-hidden />}
          {saving ?? (packSlug ? t("designer.composer.saveChanges") : t("designer.composer.save"))}
        </button>
        <p className="text-[11px] text-glitch-muted">{t("designer.composer.publishHint")}</p>
      </aside>
    </div>
  );
}

function Slider({ label, min, max, step, value, shown, onChange }: { label: string; min: number; max: number; step: number; value: number; shown: string; onChange: (v: number) => void }) {
  return (
    <label className="flex items-center gap-3 text-xs text-glitch-muted">
      <span className="w-16 shrink-0">{label}</span>
      <input type="range" min={min} max={max} step={step} value={value} onChange={(e) => onChange(Number(e.target.value))} className="flex-1 accent-(--glitch-accent)" />
      <span className="w-12 text-right tabular-nums">{shown}</span>
    </label>
  );
}
