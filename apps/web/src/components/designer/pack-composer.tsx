"use client";

import { useEffect, useMemo, useRef, useState, type DragEvent, type PointerEvent as ReactPointerEvent, type ReactNode, type RefObject } from "react";
import {
  ArrowDown,
  ArrowUp,
  Copy,
  FolderOpen,
  Hand,
  Layers,
  Loader2,
  Palette,
  Play,
  Plus,
  EyeOff,
  PencilLine,
  Redo2,
  Rocket,
  RotateCw,
  Save,
  Search,
  Shapes,
  Sparkles,
  Trash2,
  Undo2,
} from "lucide-react";
import { toast } from "sonner";

import { UserAvatar } from "@/components/common/user-avatar";
import { DecoratedAvatar, Nameplate, ProfileDecor } from "@/components/cosmetics/decorations";
import type { Me } from "@/components/cosmetics/item-preview";
import { SceneLayers } from "@/components/cosmetics/scene";
import { useBilingual } from "@/components/cosmetics/shop-view";
import { Sprite, useSheet } from "@/components/cosmetics/sprite";
import { RevealControl } from "@/components/designer/reveal-control";
import { errorMessage } from "@/components/designer/effects-tab";
import { AssetTile, Field, Select, StatusPill, prettyKey, useBundledAssets } from "@/components/designer/shared";
import { buttonVariants } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { useCatalog } from "@/hooks/cosmetics/use-cosmetics";
import { useLibrary, usePublish, useSaveCollection, useSaveItem, useSavePack, useUnpublishPack, type Workspace } from "@/hooks/cosmetics/use-designer";
import { useFormat, useT } from "@/i18n/provider";
import { slugify } from "@/lib/cosmetics/import-parse";
import { pivotTranslate, pixelScale, placement, rotateCss, type Anchor } from "@/lib/cosmetics/sprite-math";
import { previewTrigger } from "@/lib/cosmetics/triggers";
import {
  SLOT_ORDER,
  type Bilingual,
  type Blend,
  type Equipped,
  type LayerAnim,
  type Loadout,
  type Price,
  type RenderSpec,
  type SceneLayer,
  type SlotKey,
} from "@/lib/cosmetics/types";
import { cn } from "@/lib/utils";

/**
 * Pack Studio (GL-ADR-035 / GL-ADR-037): compose a whole profile look on a
 * live sample profile. Drag animations, lights and shapes onto the avatar,
 * the name, the card, the space around the card, a chat message or the
 * entrance banner; each drop attaches to that part at that point. Select a
 * layer to move it by hand (A and B handles for motion), tune it, reorder,
 * duplicate or delete it (Delete key, undo/redo), then save the whole look
 * as one priced pack.
 */

type Rarity = "COMMON" | "RARE" | "EPIC" | "LEGENDARY";

type LayerState = {
  slot: SlotKey;
  render: RenderSpec;
  rarity: Rarity;
  name: Bilingual;
  itemSlug?: string;
  itemVersion?: number;
  itemSlot?: SlotKey;
  itemStatus?: string;
  catalogSlug?: string;
  touched?: boolean;
};

type Layers = Partial<Record<SlotKey, LayerState>>;
type Zone = "avatar" | "profile.effect" | "profile.frame" | "outside" | "nameplate.base" | "message.first" | "community.entrance";
type Sel = { slot: SlotKey; layer: "main" | number } | null;

const KIND: Record<SlotKey, string> = {
  "avatar.frame": "AVATAR_DECORATION",
  "avatar.aura": "AVATAR_DECORATION",
  "nameplate.base": "NAMEPLATE",
  "profile.frame": "PROFILE_FRAME",
  "profile.effect": "PROFILE_EFFECT",
  "community.entrance": "COMMUNITY_ENTRANCE",
  "message.first": "FIRST_MESSAGE_EFFECT",
};
const SLOT_EN: Record<SlotKey, string> = {
  "avatar.frame": "Frame",
  "avatar.aura": "Aura",
  "nameplate.base": "Nameplate",
  "profile.frame": "Card frame",
  "profile.effect": "Profile effect",
  "community.entrance": "Entrance",
  "message.first": "First message",
};
const DIGITS: Record<Price["currency"], number> = { USD: 2, VND: 0 };
const MOVABLE: SlotKey[] = ["avatar.frame", "avatar.aura", "profile.effect", "community.entrance", "message.first"];
/** Surfaces that take scene layers (the others play one effect). */
const SCENE_SLOTS: SlotKey[] = ["avatar.frame", "avatar.aura", "nameplate.base", "profile.effect", "profile.frame"];
const ANCHORS: Anchor[] = ["center", "top", "bottom", "left", "right"];
const ASSET_TYPE = "application/x-glitch-asset";
const SHAPE_TYPE = "application/x-glitch-shape";
const EDGE_PX = 14;
const MAX_LAYERS = 16;
const BLENDS: Blend[] = ["normal", "screen", "lighten", "multiply", "overlay", "soft-light", "color-dodge"];
const ANIMS: LayerAnim[] = ["none", "pulse", "spin", "float", "flicker", "sweep", "twinkle"];

const defaultAnchor = (slot: SlotKey): Anchor => (slot === "profile.effect" ? "bottom" : "center");
const clampMain = (v: number) => Math.round(Math.max(-1.5, Math.min(1.5, v)) * 100) / 100;
const clampPos = (v: number) => Math.round(Math.max(-1, Math.min(2, v)) * 1000) / 1000;

/** Shape and light presets (whitelisted scene layer types). */
type ShapePreset = { id: string; layer: Omit<SceneLayer, "x" | "y"> };
const SHAPES: ShapePreset[] = [
  { id: "glow", layer: { type: "glow", w: 0.7, opacity: 0.85, blend: "screen", anim: "pulse", softness: 0.5 } },
  { id: "rays", layer: { type: "rays", w: 1.3, count: 16, opacity: 0.45, blend: "screen", anim: "spin", speed: 0.6, softness: 0.4 } },
  { id: "sparkles", layer: { type: "sparkles", w: 1, h: 1, count: 30, opacity: 1, blend: "screen", anim: "twinkle" } },
  { id: "beam", layer: { type: "beam", w: 1.4, h: 0.22, angle: -18, opacity: 0.85, blend: "screen", anim: "sweep", softness: 0.4 } },
  { id: "ring", layer: { type: "ring", w: 0.9, opacity: 0.9, blend: "screen", anim: "pulse", softness: 0.35 } },
  { id: "vignette", layer: { type: "vignette", opacity: 0.75, softness: 0.45, z: "back", colors: ["#000000"] } },
  { id: "gradient", layer: { type: "gradient", angle: 135, opacity: 0.55, blend: "overlay", z: "back" } },
];

/** Nameplate palettes (gradient + optional shine), applied in one click. */
const PALETTES: { id: string; colors: [string, string] }[] = [
  { id: "sunset", colors: ["#f97316", "#db2777"] },
  { id: "mint", colors: ["#34d399", "#0ea5e9"] },
  { id: "galaxy", colors: ["#6366f1", "#a855f7"] },
  { id: "sakura", colors: ["#f9a8d4", "#c084fc"] },
  { id: "frost", colors: ["#7dd3fc", "#c7d2fe"] },
  { id: "amber", colors: ["#f59e0b", "#7c2d12"] },
  { id: "forest", colors: ["#059669", "#1e3a8a"] },
  { id: "neon", colors: ["#22d3ee", "#e879f9"] },
  { id: "ember", colors: ["#ef4444", "#111827"] },
  { id: "dawn", colors: ["#fde68a", "#fb7185"] },
  { id: "eclipse", colors: ["#fbbf24", "#1c1917"] },
  { id: "ocean", colors: ["#0ea5e9", "#1e40af"] },
];

/* ---- left rail ---------------------------------------------------------------- */

function AssetList({ armed, onArm }: { armed: string | null; onArm: (key: string | null) => void }) {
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
    <div className="flex min-h-0 flex-1 flex-col gap-2">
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
      <ul className="grid min-h-0 flex-1 grid-cols-2 content-start gap-2 overflow-y-auto pr-1 lg:max-h-[calc(100vh-300px)]">
        {list.map((a) => (
          <li
            key={a.key}
            draggable
            onDragStart={(e) => {
              e.dataTransfer.setData(ASSET_TYPE, a.key);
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
    </div>
  );
}

function ShapeList({ colors, armed, onArm }: { colors: string[]; armed: string | null; onArm: (id: string | null) => void }) {
  const t = useT();
  return (
    <ul className="grid grid-cols-2 gap-2">
      {SHAPES.map((s) => {
        const preview: SceneLayer = { ...s.layer, x: 0.5, y: 0.5, colors: s.layer.colors ?? (s.id === "sparkles" ? ["#ffffff", colors[0]!] : colors), z: "front" };
        return (
          <li
            key={s.id}
            draggable
            onDragStart={(e) => {
              e.dataTransfer.setData(SHAPE_TYPE, s.id);
              e.dataTransfer.effectAllowed = "copy";
            }}
            className="cursor-grab active:cursor-grabbing"
          >
            <button
              type="button"
              aria-pressed={armed === s.id}
              onClick={() => onArm(armed === s.id ? null : s.id)}
              className={cn(
                "block w-full rounded-xl p-2 text-left ring-1 transition focus-visible:ring-2 focus-visible:ring-glitch-accent focus-visible:outline-none",
                armed === s.id ? "bg-glitch-accent/10 ring-2 ring-glitch-accent" : "bg-glitch-surface ring-glitch-border hover:ring-glitch-accent/50",
              )}
            >
              <span className="relative block h-20 overflow-hidden rounded-lg bg-[#14161c]">
                <SceneLayers layers={[preview]} />
              </span>
              <span className="mt-1.5 block truncate text-xs font-medium text-glitch-text">{t(`designer.shape.${s.id}`)}</span>
            </button>
          </li>
        );
      })}
    </ul>
  );
}

function PaletteList({ onApply }: { onApply: (colors: [string, string], shine: boolean) => void }) {
  const t = useT();
  const [shine, setShine] = useState(true);
  return (
    <div className="space-y-3">
      <p className="text-[11px] text-glitch-muted">{t("designer.composer.paletteHint")}</p>
      <label className="flex items-center gap-2 text-xs text-glitch-text">
        <input type="checkbox" checked={shine} onChange={(e) => setShine(e.target.checked)} className="size-4 accent-(--glitch-accent)" />
        {t("designer.composer.paletteShine")}
      </label>
      <ul className="grid grid-cols-2 gap-2">
        {PALETTES.map((p) => (
          <li key={p.id}>
            <button
              type="button"
              onClick={() => onApply(p.colors, shine)}
              className="block w-full overflow-hidden rounded-xl text-left ring-1 ring-glitch-border transition hover:ring-glitch-accent/60 focus-visible:ring-2 focus-visible:ring-glitch-accent focus-visible:outline-none"
            >
              <span className="block h-10" style={{ background: `linear-gradient(90deg, ${p.colors[0]}, ${p.colors[1]})` }} />
              <span className="block bg-glitch-surface px-2 py-1 text-xs font-medium text-glitch-text">{t(`designer.palette.${p.id}`)}</span>
            </button>
          </li>
        ))}
      </ul>
    </div>
  );
}

/* ---- stage pieces ------------------------------------------------------------- */

type Box = { cx: number; cy: number; w: number; h: number; rotate: number };

const angleDeg = (x: number, y: number) => (Math.atan2(y, x) * 180) / Math.PI;

/**
 * Transform box of the selected animation: drag a corner to resize (the
 * centre stays put), drag the round handle above it to rotate (Shift snaps
 * to 15 degrees).
 */
function Gizmo({ box, label }: { box: Box; label: { scale: string; rotate: string } }) {
  const corner = "pointer-events-auto absolute size-3.5 rounded-sm bg-white ring-2 ring-glitch-accent";
  const w = Math.max(box.w, 24);
  const h = Math.max(box.h, 24);
  return (
    <span
      className="pointer-events-none absolute z-40 outline-1 outline-glitch-accent outline-dashed"
      style={{ left: box.cx, top: box.cy, width: w, height: h, transform: `translate(-50%, -50%) rotate(${box.rotate}deg)` }}
      data-testid="gizmo"
    >
      {(
        [
          ["nw", "-top-1.5 -left-1.5 cursor-nwse-resize"],
          ["ne", "-top-1.5 -right-1.5 cursor-nesw-resize"],
          ["sw", "-bottom-1.5 -left-1.5 cursor-nesw-resize"],
          ["se", "-right-1.5 -bottom-1.5 cursor-nwse-resize"],
        ] as const
      ).map(([k, pos]) => (
        <span key={k} data-gizmo="scale" data-corner={k} title={label.scale} className={cn(corner, pos)} />
      ))}
      <span className="absolute -top-7 left-1/2 h-7 w-px -translate-x-1/2 bg-glitch-accent" aria-hidden />
      <span
        data-gizmo="rotate"
        title={label.rotate}
        className="pointer-events-auto absolute -top-10 left-1/2 grid size-5 -translate-x-1/2 cursor-grab place-items-center rounded-full bg-glitch-accent text-glitch-bg ring-2 ring-white active:cursor-grabbing"
      >
        <RotateCw className="size-3" aria-hidden />
      </span>
    </span>
  );
}

/** Handles of the selected scene layer: A (position / motion start), B (motion end) and the path. */
function Handles({ layer }: { layer?: SceneLayer }) {
  if (!layer || layer.type === "gradient" || layer.type === "vignette") return null;
  const a = layer.motion ? layer.motion.from : [layer.x, layer.y];
  const b = layer.motion?.to;
  const dot = "pointer-events-auto absolute z-40 grid size-6 -translate-x-1/2 -translate-y-1/2 cursor-move place-items-center rounded-full text-[10px] font-bold ring-2";
  return (
    <>
      {b ? (
        <svg className="pointer-events-none absolute inset-0 z-30 size-full overflow-visible" aria-hidden>
          <line x1={`${a[0]! * 100}%`} y1={`${a[1]! * 100}%`} x2={`${b[0] * 100}%`} y2={`${b[1] * 100}%`} stroke="white" strokeWidth={2} strokeDasharray="6 5" opacity={0.85} />
        </svg>
      ) : null}
      <span data-handle="a" className={cn(dot, "bg-glitch-accent text-glitch-bg ring-white")} style={{ left: `${a[0]! * 100}%`, top: `${a[1]! * 100}%` }}>
        A
      </span>
      {b ? (
        <span data-handle="b" className={cn(dot, "bg-amber-400 text-glitch-bg ring-white")} style={{ left: `${b[0] * 100}%`, top: `${b[1] * 100}%` }}>
          B
        </span>
      ) : null}
    </>
  );
}

function EntrancePreview({ layer, me, hostRef }: { layer?: LayerState; me: Me; hostRef: RefObject<HTMLSpanElement | null> }) {
  const t = useT();
  const sheet = useSheet(layer?.render.asset || undefined);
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
        {layer?.render.asset && sheet ? (
          <span
            className="pointer-events-none absolute z-10"
            style={{ left: `${at.left}%`, top: `${at.top}%`, transform: pivotTranslate(sheet, scale) + rotateCss(layer.render.rotate) }}
            data-fx-asset={layer.render.asset}
            aria-hidden
          >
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

function MessagePreview({ layer, look, me, hostRef }: { layer?: LayerState; look: Loadout; me: Me; hostRef: RefObject<HTMLDivElement | null> }) {
  const t = useT();
  const sheet = useSheet(layer?.render.asset || undefined);
  const scale = sheet ? pixelScale(sheet, 150 * (layer?.render.scale ?? 1)) : 1;
  const size = sheet ? Math.max(sheet.w, sheet.h) * scale : 0;
  const [dx, dy] = layer?.render.offset ?? [0, 0];
  return (
    <div ref={hostRef} className="relative flex gap-3 rounded-xl bg-[#1e1f24] p-3 ring-1 ring-white/10">
      <DecoratedAvatar loadout={look} size={40}>
        <UserAvatar name={me.name} dicebearSeed={me.seed} size="md" />
      </DecoratedAvatar>
      <div className="min-w-0">
        <p className="text-sm font-semibold text-white">
          {me.name} <span className="ml-1 text-[11px] font-normal text-white/50">10:17</span>
        </p>
        <p className="text-sm text-white/85">{t("designer.composer.sampleMessage")}</p>
      </div>
      {layer?.render.asset && sheet ? (
        <span
          className="pointer-events-none absolute z-20"
          style={{ left: 72 + dx * size, top: `calc(50% + ${dy * size}px)`, transform: "translate(-50%, -50%)" + rotateCss(layer.render.rotate) }}
          data-fx-asset={layer.render.asset}
          aria-hidden
        >
          <Sprite asset={layer.render.asset} mode="loop" scale={scale} opacity={layer.render.opacity} />
        </span>
      ) : null}
    </div>
  );
}

function Slider({ label, min, max, step, value, shown, onChange }: { label: string; min: number; max: number; step: number; value: number; shown: string; onChange: (v: number) => void }) {
  return (
    <label className="flex items-center gap-3 text-xs text-glitch-muted">
      <span className="w-20 shrink-0">{label}</span>
      <input type="range" min={min} max={max} step={step} value={value} onChange={(e) => onChange(Number(e.target.value))} className="min-w-0 flex-1 accent-(--glitch-accent)" />
      <span className="w-12 text-right tabular-nums">{shown}</span>
    </label>
  );
}

function ColorRow({ count, colors, fallback, label, onChange }: { count: number; colors?: string[]; fallback: string[]; label: string; onChange: (c: string[]) => void }) {
  const t = useT();
  return (
    <div className="flex items-center gap-2">
      {Array.from({ length: count }, (_, i) => (
        <input
          key={i}
          type="color"
          aria-label={t("designer.effect.color", { n: i + 1 })}
          value={colors?.[i] ?? fallback[i] ?? fallback[0] ?? "#ffffff"}
          onChange={(e) => {
            const next = Array.from({ length: count }, (_, k) => colors?.[k] ?? fallback[k] ?? fallback[0] ?? "#ffffff");
            next[i] = e.target.value.toLowerCase();
            onChange(next);
          }}
          className="h-8 w-11 cursor-pointer rounded-md border border-glitch-border bg-transparent"
        />
      ))}
      <span className="text-[11px] text-glitch-muted">{label}</span>
    </div>
  );
}

/* ---- the studio --------------------------------------------------------------- */

export function PackComposer({ ws, me }: { ws: Workspace; me: Me }) {
  const t = useT();
  const name = useBilingual();
  const fmt = useFormat();
  const catalog = useCatalog();
  const saveItem = useSaveItem();
  const saveSet = useSavePack();
  const publishCol = usePublish();
  const unpublish = useUnpublishPack();
  const saveCollection = useSaveCollection();

  const [layers, setLayersRaw] = useState<Layers>({});
  const [hist, setHist] = useState<{ past: Layers[]; future: Layers[] }>({ past: [], future: [] });
  const [sel, setSel] = useState<Sel>(null);
  const [rail, setRail] = useState<"assets" | "shapes" | "palettes">("assets");
  const [armedAsset, setArmedAsset] = useState<string | null>(null);
  const [armedShape, setArmedShape] = useState<string | null>(null);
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

  const stageRef = useRef<HTMLDivElement | null>(null);
  const cardRef = useRef<HTMLDivElement | null>(null);
  const avatarRef = useRef<HTMLDivElement | null>(null);
  const plateRef = useRef<HTMLDivElement | null>(null);
  const messageRef = useRef<HTMLDivElement | null>(null);
  const entranceRef = useRef<HTMLSpanElement | null>(null);
  const entranceZoneRef = useRef<HTMLDivElement | null>(null);
  const drag = useRef<{
    kind: "main" | "a" | "b" | "scale" | "rotate";
    slot: SlotKey;
    index?: number;
    /** Scale / rotate: the layer centre (viewport px), the start distance or angle and value. */
    cx?: number;
    cy?: number;
    from?: number;
    value?: number;
  } | null>(null);
  const [box, setBox] = useState<Box | null>(null);

  const col = ws.collections.find((c) => c.slug === collection);
  const colors = col?.colors?.length ? col.colors : ["#fbbf24", "#f97316"];
  const look: Loadout = useMemo(
    () => ({
      user_id: "composer",
      version: 0,
      slots: Object.fromEntries(Object.values(layers).map((l) => [l!.slot, { item: "draft", kind: KIND[l!.slot], revision: 1, render: l!.render } satisfies Equipped])),
    }),
    [layers],
  );
  const selLayer = sel ? layers[sel.slot] : undefined;
  const selScene = sel && sel.layer !== "main" ? selLayer?.render.scene?.[sel.layer] : undefined;
  const filled = Object.keys(layers).length;
  const free = !amount.trim() || Number(amount.replace(",", ".")) === 0;
  const parsed = Number(amount.replace(",", "."));
  const priceOk = free || (Number.isFinite(parsed) && parsed > 0 && parsed <= 1_000_000);
  const price: Price | null = free || !priceOk ? null : { amount_minor: Math.round(parsed * 10 ** DIGITS[currency]), currency };
  const canSave =
    !saving && filled >= 2 && Boolean(layers["community.entrance"]) && priceOk && packName.en.trim() !== "" && packName.vi.trim() !== "" && (Boolean(collection) || newCollection);

  /* ---- history -------------------------------------------------------------- */

  /** Change the layers; `record` pushes an undo step (a drag records once, at its start). */
  const setLayers = (fn: (prev: Layers) => Layers, record = true) => {
    const next = fn(layers);
    if (next === layers) return;
    if (record) setHist((h) => ({ past: [...h.past.slice(-49), layers], future: [] }));
    setLayersRaw(next);
  };
  const checkpoint = () => setHist((h) => ({ past: [...h.past.slice(-49), layers], future: [] }));
  const undo = () => {
    const prev = hist.past[hist.past.length - 1];
    if (!prev) return;
    setHist({ past: hist.past.slice(0, -1), future: [layers, ...hist.future] });
    setLayersRaw(prev);
    setSel(null);
  };
  const redo = () => {
    const next = hist.future[0];
    if (!next) return;
    setHist({ past: [...hist.past, layers], future: hist.future.slice(1) });
    setLayersRaw(next);
    setSel(null);
  };

  /* ---- geometry --------------------------------------------------------------- */

  const inside = (el: HTMLElement | null, x: number, y: number, pad = 0) => {
    if (!el) return false;
    const r = el.getBoundingClientRect();
    return x >= r.left - pad && x <= r.right + pad && y >= r.top - pad && y <= r.bottom + pad;
  };

  const zoneAt = (x: number, y: number): Zone | null => {
    if (inside(avatarRef.current, x, y, 6)) return "avatar";
    if (inside(plateRef.current, x, y)) return "nameplate.base";
    if (inside(entranceZoneRef.current, x, y)) return "community.entrance";
    if (inside(messageRef.current, x, y)) return "message.first";
    if (inside(cardRef.current, x, y)) {
      const r = cardRef.current!.getBoundingClientRect();
      const edge = x - r.left < EDGE_PX || r.right - x < EDGE_PX || y - r.top < EDGE_PX || r.bottom - y < EDGE_PX;
      return edge ? "profile.frame" : "profile.effect";
    }
    if (inside(stageRef.current, x, y)) return "outside";
    return null;
  };

  /** The box a slot's scene coordinates are relative to. */
  const hostEl = (slot: SlotKey): HTMLElement | null => {
    if (slot === "avatar.frame" || slot === "avatar.aura") return avatarRef.current;
    if (slot === "nameplate.base") return plateRef.current;
    if (slot === "profile.effect" || slot === "profile.frame") return cardRef.current;
    if (slot === "community.entrance") return entranceRef.current;
    return messageRef.current;
  };

  const scenePoint = (slot: SlotKey, x: number, y: number): [number, number] | null => {
    const el = hostEl(slot);
    if (!el) return null;
    const r = el.getBoundingClientRect();
    return [clampPos((x - r.left) / r.width), clampPos((y - r.top) / r.height)];
  };

  /** Main-sprite offset from a viewport point (matches each surface's renderer). */
  const mainOffset = (slot: SlotKey, x: number, y: number, render: RenderSpec): [number, number] | undefined => {
    if (!MOVABLE.includes(slot)) return undefined;
    if (slot === "message.first") {
      const el = messageRef.current;
      if (!el) return undefined;
      const r = el.getBoundingClientRect();
      const size = 150 * (render.scale ?? 1);
      return [clampMain((x - (r.left + 72)) / size), clampMain((y - (r.top + r.height / 2)) / size)];
    }
    const el = hostEl(slot);
    if (!el) return undefined;
    const r = el.getBoundingClientRect();
    const base = placement(render.anchor ?? defaultAnchor(slot), [0, 0]);
    return [clampMain((x - r.left) / r.width - base.left / 100), clampMain((y - r.top) / r.height - base.top / 100)];
  };

  /* ---- layer edits -------------------------------------------------------------- */

  const fresh = (slot: SlotKey, prev?: LayerState): LayerState =>
    prev ?? {
      slot,
      render: { asset: "", scale: 1, opacity: 1, colors },
      rarity: slot === "community.entrance" ? "LEGENDARY" : "EPIC",
      name: { en: `${packName.en || "Pack"} · ${SLOT_EN[slot]}`, vi: `${packName.vi || "Gói"} · ${t(`cosmetics.slot.${slot}`)}` },
    };

  const addScene = (slot: SlotKey, layer: SceneLayer) => {
    const count = layers[slot]?.render.scene?.length ?? 0;
    if (count >= MAX_LAYERS) {
      toast.error(t("designer.composer.tooManyLayers", { n: MAX_LAYERS }));
      return;
    }
    setLayers((prev) => {
      const l = fresh(slot, prev[slot]);
      return { ...prev, [slot]: { ...l, catalogSlug: undefined, touched: true, render: { ...l.render, scene: [...(l.render.scene ?? []), layer] } } };
    });
    setSel({ slot, layer: count });
  };

  const setMain = (slot: SlotKey, asset: string, x?: number, y?: number) => {
    setLayers((prev) => {
      const l = fresh(slot, prev[slot]);
      const render: RenderSpec = { ...l.render, asset };
      if (x !== undefined && y !== undefined) {
        const off = mainOffset(slot, x, y, render);
        if (off) render.offset = off;
      }
      return { ...prev, [slot]: { ...l, render, catalogSlug: undefined, touched: true } };
    });
    setSel({ slot, layer: "main" });
  };

  /** Where a dropped animation goes. */
  const dropAsset = (asset: string, zone: Zone, x: number, y: number) => {
    const sprite = (slot: SlotKey) => {
      const p = scenePoint(slot, x, y);
      if (p) addScene(slot, { type: "sprite", asset, x: p[0], y: p[1], scale: 1, opacity: 1, z: "front" });
    };
    switch (zone) {
      case "avatar":
        if (!layers["avatar.frame"]?.render.asset) return setMain("avatar.frame", asset, x, y);
        if (!layers["avatar.aura"]?.render.asset) return setMain("avatar.aura", asset, x, y);
        return sprite("avatar.frame");
      case "nameplate.base":
        return sprite("nameplate.base"); // positioned, movable anywhere on the band
      case "profile.effect":
        if (!layers["profile.effect"]?.render.asset) return setMain("profile.effect", asset, x, y);
        return sprite("profile.effect");
      case "profile.frame":
      case "outside":
        return sprite("profile.frame"); // around and outside the card
      case "message.first":
      case "community.entrance":
        return setMain(zone, asset, x, y);
    }
  };

  const dropShape = (id: string, zone: Zone, x: number, y: number) => {
    const preset = SHAPES.find((s) => s.id === id);
    if (!preset) return;
    const slot: SlotKey | null =
      zone === "avatar" ? "avatar.frame" : zone === "nameplate.base" ? "nameplate.base" : zone === "profile.effect" ? "profile.effect" : zone === "profile.frame" || zone === "outside" ? "profile.frame" : null;
    if (!slot) {
      toast.message(t("designer.composer.shapesWhere"));
      return;
    }
    const p = scenePoint(slot, x, y) ?? [0.5, 0.5];
    addScene(slot, {
      ...preset.layer,
      x: p[0],
      y: p[1],
      colors: preset.layer.colors ?? (id === "sparkles" ? ["#ffffff", colors[0]!] : [colors[0]!, colors[1] ?? colors[0]!]),
    });
  };

  const patchMain = (slot: SlotKey, p: Partial<LayerState>, render?: Partial<RenderSpec>, record = true) =>
    setLayers((prev) => {
      const l = prev[slot];
      if (!l) return prev;
      return { ...prev, [slot]: { ...l, ...p, render: { ...l.render, ...(render ?? {}) }, catalogSlug: undefined, touched: true } };
    }, record);

  const patchScene = (slot: SlotKey, i: number, p: Partial<SceneLayer>, record = true) =>
    setLayers((prev) => {
      const l = prev[slot];
      const scene = l?.render.scene;
      if (!l || !scene?.[i]) return prev;
      const next = scene.map((x, k) => (k === i ? { ...x, ...p } : x));
      return { ...prev, [slot]: { ...l, render: { ...l.render, scene: next }, catalogSlug: undefined, touched: true } };
    }, record);

  const removeSelected = () => {
    if (!sel) return;
    setLayers((prev) => {
      const l = prev[sel.slot];
      if (!l) return prev;
      if (sel.layer === "main") {
        // Removing the main animation keeps the slot's scene; an empty slot goes away.
        if (!l.render.scene?.length) {
          const next = { ...prev };
          delete next[sel.slot];
          return next;
        }
        return { ...prev, [sel.slot]: { ...l, render: { ...l.render, asset: "", offset: undefined }, touched: true } };
      }
      const scene = (l.render.scene ?? []).filter((_, k) => k !== sel.layer);
      if (!scene.length && !l.render.asset) {
        const next = { ...prev };
        delete next[sel.slot];
        return next;
      }
      return { ...prev, [sel.slot]: { ...l, render: { ...l.render, scene }, touched: true } };
    });
    setSel(null);
  };

  const removeSlot = (slot: SlotKey) => {
    setLayers((prev) => {
      const next = { ...prev };
      delete next[slot];
      return next;
    });
    if (sel?.slot === slot) setSel(null);
  };

  const moveScene = (dir: -1 | 1) => {
    if (!sel || sel.layer === "main") return;
    const i = sel.layer;
    const j = i + dir;
    const scene = layers[sel.slot]?.render.scene ?? [];
    if (j < 0 || j >= scene.length) return;
    setLayers((prev) => {
      const l = prev[sel.slot]!;
      const s = [...(l.render.scene ?? [])];
      [s[i], s[j]] = [s[j]!, s[i]!];
      return { ...prev, [sel.slot]: { ...l, render: { ...l.render, scene: s }, touched: true } };
    });
    setSel({ slot: sel.slot, layer: j });
  };

  const duplicate = () => {
    if (!sel || sel.layer === "main" || !selScene) return;
    addScene(sel.slot, { ...selScene, x: clampPos(selScene.x + 0.06), y: clampPos(selScene.y + 0.06), motion: selScene.motion ? { ...selScene.motion } : undefined });
  };

  const moveSlotTo = (from: SlotKey, to: SlotKey) => {
    setLayers((prev) => {
      const l = prev[from];
      if (!l || prev[to]) return prev;
      const next = { ...prev };
      delete next[from];
      next[to] = { ...l, slot: to, touched: true };
      return next;
    });
    setSel({ slot: to, layer: "main" });
  };

  const applyPalette = (c: [string, string], shine: boolean) => {
    setLayers((prev) => {
      const l = fresh("nameplate.base", prev["nameplate.base"]);
      const keep = (l.render.scene ?? []).filter((x) => x.type !== "gradient" && !(x.type === "beam" && x.anim === "sweep" && x.z === "back"));
      const scene: SceneLayer[] = [
        { type: "gradient", x: 0.5, y: 0.5, angle: 90, colors: [c[0], c[1]], opacity: 0.9, blend: "normal", z: "back" },
        ...(shine ? [{ type: "beam", x: 0.5, y: 0.5, w: 0.5, h: 1.6, angle: 20, colors: ["#ffffff"], opacity: 0.35, blend: "screen", anim: "sweep", speed: 0.6, softness: 0.5, z: "back" } satisfies SceneLayer] : []),
        ...keep,
      ];
      return { ...prev, "nameplate.base": { ...l, render: { ...l.render, colors: [c[0], c[1]], scene }, catalogSlug: undefined, touched: true } };
    });
    setSel({ slot: "nameplate.base", layer: 0 });
  };

  /* ---- stage events ----------------------------------------------------------------- */

  const onDragOver = (e: DragEvent) => {
    const types = [...e.dataTransfer.types];
    if (!types.includes(ASSET_TYPE) && !types.includes(SHAPE_TYPE)) return;
    e.preventDefault();
    e.dataTransfer.dropEffect = "copy";
    setHoverZone(zoneAt(e.clientX, e.clientY));
  };
  const onDrop = (e: DragEvent) => {
    setHoverZone(null);
    const asset = e.dataTransfer.getData(ASSET_TYPE);
    const shape = e.dataTransfer.getData(SHAPE_TYPE);
    if (!asset && !shape) return;
    e.preventDefault();
    const z = zoneAt(e.clientX, e.clientY);
    if (!z) return;
    if (asset) dropAsset(asset, z, e.clientX, e.clientY);
    else dropShape(shape, z, e.clientX, e.clientY);
  };

  /** Nearest scene layer of a slot to a point (within 48 px), for click-to-select. */
  const pickScene = (slot: SlotKey, x: number, y: number): number | null => {
    const el = hostEl(slot);
    const scene = layers[slot]?.render.scene;
    if (!el || !scene?.length) return null;
    const r = el.getBoundingClientRect();
    let best: number | null = null;
    let bestD = 48;
    scene.forEach((l, i) => {
      if (l.type === "gradient" || l.type === "vignette") return;
      const p = l.motion ? l.motion.from : [l.x, l.y];
      const d = Math.hypot(r.left + p[0]! * r.width - x, r.top + p[1]! * r.height - y);
      if (d < bestD) {
        bestD = d;
        best = i;
      }
    });
    return best;
  };

  const startDrag = (e: ReactPointerEvent, d: NonNullable<typeof drag.current>) => {
    drag.current = d;
    checkpoint(); // one undo step for the whole drag
    (e.currentTarget as HTMLElement).setPointerCapture(e.pointerId);
  };

  const onPointerDown = (e: ReactPointerEvent) => {
    const g = (e.target as HTMLElement).closest<HTMLElement>("[data-gizmo]");
    const stage = stageRef.current?.getBoundingClientRect();
    if (g && sel && box && stage) {
      const cx = stage.left + box.cx;
      const cy = stage.top + box.cy;
      const cur = sel.layer === "main" ? layers[sel.slot]?.render : layers[sel.slot]?.render.scene?.[sel.layer];
      if (!cur) return;
      const rotate = g.dataset.gizmo === "rotate";
      startDrag(e, {
        kind: rotate ? "rotate" : "scale",
        slot: sel.slot,
        index: sel.layer === "main" ? undefined : sel.layer,
        cx,
        cy,
        from: rotate ? angleDeg(e.clientX - cx, e.clientY - cy) : Math.max(4, Math.hypot(e.clientX - cx, e.clientY - cy)),
        value: rotate ? (cur.rotate ?? 0) : (cur.scale ?? 1),
      });
      return;
    }
    const handle = (e.target as HTMLElement).closest<HTMLElement>("[data-handle]");
    if (handle && sel && sel.layer !== "main") {
      startDrag(e, { kind: handle.dataset.handle === "b" ? "b" : "a", slot: sel.slot, index: sel.layer });
      return;
    }
    const z = zoneAt(e.clientX, e.clientY);
    if (!z) return;
    if (armedAsset) {
      dropAsset(armedAsset, z, e.clientX, e.clientY);
      setArmedAsset(null);
      return;
    }
    if (armedShape) {
      dropShape(armedShape, z, e.clientX, e.clientY);
      setArmedShape(null);
      return;
    }
    // Select: a scene layer under the pointer first, else the zone's main animation.
    const candidates: SlotKey[] =
      z === "avatar" ? ["avatar.frame", "avatar.aura"] : z === "outside" || z === "profile.frame" ? ["profile.frame"] : z === "profile.effect" ? ["profile.effect", "profile.frame"] : [z];
    for (const slot of candidates) {
      const i = pickScene(slot, e.clientX, e.clientY);
      if (i !== null) {
        setSel({ slot, layer: i });
        startDrag(e, { kind: "a", slot, index: i });
        return;
      }
    }
    const slot = candidates.find((s) => layers[s]?.render.asset);
    if (!slot) return;
    setSel({ slot, layer: "main" });
    if (MOVABLE.includes(slot)) startDrag(e, { kind: "main", slot });
  };

  const onPointerMove = (e: ReactPointerEvent) => {
    const d = drag.current;
    if (!d) return;
    if ((d.kind === "scale" || d.kind === "rotate") && d.cx !== undefined && d.cy !== undefined && d.from !== undefined && d.value !== undefined) {
      const main = d.index === undefined;
      let patch: { scale?: number; rotate?: number };
      if (d.kind === "scale") {
        const [lo, hi] = main ? [0.25, 4] : [0.2, 6];
        patch = { scale: Math.round(Math.min(hi, Math.max(lo, (d.value * Math.hypot(e.clientX - d.cx, e.clientY - d.cy)) / d.from)) * 100) / 100 };
      } else {
        let deg = d.value + angleDeg(e.clientX - d.cx, e.clientY - d.cy) - d.from;
        deg = ((((deg + 180) % 360) + 360) % 360) - 180;
        if (e.shiftKey) deg = Math.round(deg / 15) * 15;
        patch = { rotate: Math.round(deg) };
      }
      if (main) patchMain(d.slot, {}, patch, false);
      else patchScene(d.slot, d.index!, patch, false);
      return;
    }
    if (d.kind === "main") {
      const l = layers[d.slot];
      const off = l ? mainOffset(d.slot, e.clientX, e.clientY, l.render) : undefined;
      if (off) patchMain(d.slot, {}, { offset: off }, false);
      return;
    }
    const p = scenePoint(d.slot, e.clientX, e.clientY);
    const cur = d.index !== undefined ? layers[d.slot]?.render.scene?.[d.index] : undefined;
    if (!p || !cur || d.index === undefined) return;
    if (cur.motion) {
      const motion = { ...cur.motion, [d.kind === "b" ? "to" : "from"]: p };
      patchScene(d.slot, d.index, d.kind === "a" ? { motion, x: p[0], y: p[1] } : { motion }, false);
    } else patchScene(d.slot, d.index, { x: p[0], y: p[1] }, false);
  };
  const onPointerUp = () => {
    drag.current = null;
  };

  // The selected animation's box on the stage, for the scale / rotate handles.
  useEffect(() => {
    if (!sel) return;
    const measure = () => {
      const stage = stageRef.current;
      const host = hostEl(sel.slot);
      const l = layers[sel.slot];
      if (!stage || !host || !l) return setBox(null);
      let el: HTMLElement | null = null;
      let rotate = 0;
      if (sel.layer === "main") {
        if (!l.render.asset) return setBox(null);
        el = host.querySelector<HTMLElement>(`[data-fx-asset="${CSS.escape(l.render.asset)}"]`);
        rotate = l.render.rotate ?? 0;
      } else {
        const sc = l.render.scene?.[sel.layer];
        if (!sc || sc.type !== "sprite") return setBox(null);
        // Several surfaces share a host (profile frame and effect): take the copy nearest the layer's point.
        const hr = host.getBoundingClientRect();
        const want = [hr.left + sc.x * hr.width, hr.top + sc.y * hr.height];
        let best = Infinity;
        host.querySelectorAll<HTMLElement>(`[data-fx-scene="${sel.layer}"]`).forEach((c) => {
          const r = c.getBoundingClientRect();
          const dd = Math.hypot(r.left + r.width / 2 - want[0]!, r.top + r.height / 2 - want[1]!);
          if (dd < best) {
            best = dd;
            el = c;
          }
        });
        rotate = sc.rotate ?? 0;
      }
      const found = el as HTMLElement | null;
      if (!found || !found.offsetWidth) return setBox(null);
      const sr = stage.getBoundingClientRect();
      const r = found.getBoundingClientRect();
      const next = { cx: r.left + r.width / 2 - sr.left, cy: r.top + r.height / 2 - sr.top, w: found.offsetWidth, h: found.offsetHeight, rotate };
      setBox((b) => (b && Math.abs(b.cx - next.cx) < 0.5 && Math.abs(b.cy - next.cy) < 0.5 && b.w === next.w && b.h === next.h && b.rotate === next.rotate ? b : next));
    };
    const first = window.requestAnimationFrame(measure);
    const id = window.setInterval(measure, 120);
    return () => {
      window.cancelAnimationFrame(first);
      window.clearInterval(id);
    };
  }, [sel, layers]);

  // Keyboard: Delete removes the selection, Ctrl+Z / Ctrl+Y undo / redo, Esc deselects (not while typing).
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      const el = e.target as HTMLElement | null;
      if (el && (el.tagName === "INPUT" || el.tagName === "TEXTAREA" || el.tagName === "SELECT" || el.isContentEditable)) return;
      if ((e.key === "Delete" || e.key === "Backspace") && sel) {
        e.preventDefault();
        removeSelected();
      } else if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === "z" && !e.shiftKey) {
        e.preventDefault();
        undo();
      } else if ((e.ctrlKey || e.metaKey) && (e.key.toLowerCase() === "y" || (e.key.toLowerCase() === "z" && e.shiftKey))) {
        e.preventDefault();
        redo();
      } else if (e.key === "Escape") {
        setSel(null);
        setArmedAsset(null);
        setArmedShape(null);
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  });

  /* ---- load and save ------------------------------------------------------------------ */

  const openPack = (slug: string) => {
    const set = ws.sets.find((s) => s.slug === slug);
    if (!set) return;
    const next: Layers = {};
    for (const [slot, itemSlug] of Object.entries(set.slots) as [SlotKey, string][]) {
      const di = ws.items.find((i) => i.slug === itemSlug);
      if (di) {
        next[slot] = { slot, render: { scale: 1, opacity: 1, ...di.render }, rarity: di.rarity, name: di.name, itemSlug: di.slug, itemVersion: di.version, itemSlot: di.slots[0], itemStatus: di.status };
        continue;
      }
      const ci = catalog.data?.items.find((i) => i.slug === itemSlug);
      if (ci) next[slot] = { slot, render: ci.render, rarity: ci.rarity, name: ci.name, catalogSlug: ci.slug };
    }
    setLayersRaw(next);
    setHist({ past: [], future: [] });
    setPackSlug(set.slug);
    setPackVersion(set.version);
    setPackName(set.name);
    setPackDesc(set.description);
    setCollection(set.collection);
    setNewCollection(false);
    setAmount(set.price && set.price.amount_minor > 0 ? String(set.price.amount_minor / 10 ** DIGITS[set.price.currency]) : "");
    setCurrency(set.price?.currency ?? "USD");
    setSel(null);
  };

  const startNew = () => {
    setLayers(() => ({}));
    setPackSlug(undefined);
    setPackVersion(0);
    setPackName({ en: "", vi: "" });
    setPackDesc({ en: "", vi: "" });
    setAmount("");
    setSel(null);
  };

  const cleanRender = (l: LayerState): RenderSpec => {
    const premium = l.slot === "community.entrance" && l.rarity === "LEGENDARY";
    const scene = SCENE_SLOTS.includes(l.slot) ? l.render.scene : undefined;
    return {
      ...l.render,
      offset: l.render.offset && (l.render.offset[0] || l.render.offset[1]) ? l.render.offset : undefined,
      scale: l.render.scale === 1 ? undefined : l.render.scale,
      rotate: l.render.rotate ? l.render.rotate : undefined,
      opacity: l.render.opacity === 1 ? undefined : l.render.opacity,
      shake: premium ? l.render.shake : undefined,
      cinematic: premium ? l.render.cinematic : undefined,
      scene: scene?.length ? scene : undefined,
    };
  };

  const save = async () => {
    const empty = (Object.values(layers) as LayerState[]).find((l) => !l.render.asset && !(SCENE_SLOTS.includes(l.slot) && l.render.scene?.length));
    if (empty) {
      toast.error(t("designer.composer.emptyLayer", { slot: t(`cosmetics.slot.${empty.slot}`) }));
      return;
    }
    try {
      let colSlug = collection;
      if (newCollection || !colSlug) {
        setSaving(t("designer.composer.savingCollection"));
        const c = await saveCollection.mutateAsync({ theme: slugify(packName.en), name: packName, description: packDesc, colors: colors.slice(0, 2), expected_version: 0 });
        colSlug = c.slug;
        setCollection(c.slug);
        setNewCollection(false);
      }
      const slots: Partial<Record<SlotKey, string>> = {};
      const entries = Object.values(layers) as LayerState[];
      const saved: Layers = { ...layers };
      for (const [i, l] of entries.entries()) {
        setSaving(t("designer.composer.savingLayer", { n: i + 1, total: entries.length }));
        if (l.catalogSlug && !l.touched) {
          slots[l.slot] = l.catalogSlug;
          continue;
        }
        const reuse = l.itemSlug && (l.itemStatus === "DRAFT" || l.itemSlot === l.slot);
        const it = await saveItem.mutateAsync({
          slug: reuse ? l.itemSlug : undefined,
          slot: l.slot,
          collection: colSlug,
          rarity: l.rarity,
          name: { en: l.name.en.trim() || `${packName.en} · ${SLOT_EN[l.slot]}`, vi: l.name.vi.trim() || `${packName.vi} · ${l.slot}` },
          render: cleanRender(l),
          expected_version: reuse ? (l.itemVersion ?? 0) : 0,
        });
        slots[l.slot] = it.slug;
        saved[l.slot] = { ...l, itemSlug: it.slug, itemVersion: it.version, itemSlot: l.slot, itemStatus: it.status, touched: false };
      }
      setLayersRaw(saved);
      setSaving(t("designer.composer.savingPack"));
      const set = await saveSet.mutateAsync({ slug: packSlug, collection: colSlug, name: packName, description: packDesc, slots, price, expected_version: Math.max(packVersion, packInfo?.version ?? 0) });
      setPackSlug(set.slug);
      setPackVersion(set.version);
      toast.success(t("designer.composer.saved"));
    } catch (e) {
      toast.error(errorMessage(t, e));
    } finally {
      setSaving(null);
    }
  };

  /* ---- render ---------------------------------------------------------------------------- */

  const zoneLabel = (z: Zone) => {
    if (z === "avatar") return t(`designer.composer.zone.${!layers["avatar.frame"]?.render.asset ? "avatar" : !layers["avatar.aura"]?.render.asset ? "aura" : "avatarScene"}`);
    if (z === "outside") return t("designer.composer.zone.outside");
    return t(`designer.composer.zone.${z}`);
  };
  const ring = (zs: Zone[]) => cn("rounded-2xl transition", hoverZone && zs.includes(hoverZone) && "outline-2 outline-offset-4 outline-dashed outline-glitch-accent");
  const handlesFor = (slots: SlotKey[]) => (sel && sel.layer !== "main" && slots.includes(sel.slot) ? <Handles layer={selScene} /> : null);
  // Every pack, retired ones too: they reopen as drafts to edit and publish again.
  const packs = ws.sets;
  const packInfo = packSlug ? ws.sets.find((s) => s.slug === packSlug) : undefined;
  const packStatus = packInfo?.status;
  const packCol = packInfo ? ws.collections.find((c) => c.slug === packInfo.collection) : undefined;
  const lifecycleBusy = publishCol.isPending || unpublish.isPending;
  const takeOff = () => {
    if (!packInfo) return;
    unpublish.mutate(
      { slug: packInfo.slug, expected_version: Math.max(packVersion, packInfo.version) },
      {
        onSuccess: (p) => {
          setPackVersion(p.version);
          toast.success(packStatus === "RETIRED" ? t("designer.composer.reopened") : t("designer.composer.unpublished"));
        },
        onError: (e) => toast.error(errorMessage(t, e)),
      },
    );
  };
  const putOn = () => {
    if (!packCol) return;
    publishCol.mutate(
      { slug: packCol.slug, expected_version: packCol.version },
      { onSuccess: () => toast.success(t("designer.composer.publishedPack")), onError: (e) => toast.error(errorMessage(t, e)) },
    );
  };
  const armed = armedAsset || armedShape;

  let inspector: ReactNode;
  if (!sel || !selLayer) {
    inspector = <p className="rounded-2xl bg-glitch-surface p-4 text-sm text-glitch-muted ring-1 ring-glitch-border">{t("designer.composer.selectHint")}</p>;
  } else if (sel.layer === "main") {
    const s = sel.slot;
    const r = selLayer.render;
    inspector = (
      <div className="space-y-3 rounded-2xl bg-glitch-surface p-4 ring-1 ring-glitch-border">
        <div className="flex items-center justify-between gap-2">
          <h3 className="text-sm font-semibold text-glitch-text">{t("designer.composer.layerTitle", { slot: t(`cosmetics.slot.${s}`) })}</h3>
          <button type="button" onClick={removeSelected} className={cn(buttonVariants({ size: "sm", variant: "ghost" }), "gap-1 text-glitch-danger")}>
            <Trash2 className="size-3.5" aria-hidden /> {t("designer.composer.removeLayer")}
          </button>
        </div>
        {s === "avatar.frame" || s === "avatar.aura" ? (
          <div role="radiogroup" aria-label={t("designer.composer.attachAs")} className="flex gap-1">
            {(["avatar.frame", "avatar.aura"] as const).map((x) => (
              <button
                key={x}
                type="button"
                role="radio"
                aria-checked={s === x}
                disabled={s !== x && Boolean(layers[x])}
                onClick={() => moveSlotTo(s, x)}
                className={cn("flex-1 rounded-md px-2 py-1 text-xs ring-1 disabled:opacity-40", s === x ? "bg-glitch-accent text-glitch-bg ring-glitch-accent" : "text-glitch-muted ring-glitch-border")}
              >
                {t(`cosmetics.slot.${x}`)}
              </button>
            ))}
          </div>
        ) : null}
        <div className="grid grid-cols-2 gap-2">
          <Field label={t("designer.nameEn")} htmlFor="ly-en">
            <Input id="ly-en" value={selLayer.name.en} maxLength={80} onChange={(e) => patchMain(s, { name: { ...selLayer.name, en: e.target.value } })} />
          </Field>
          <Field label={t("designer.nameVi")} htmlFor="ly-vi">
            <Input id="ly-vi" value={selLayer.name.vi} maxLength={80} onChange={(e) => patchMain(s, { name: { ...selLayer.name, vi: e.target.value } })} />
          </Field>
        </div>
        <Field label={t("designer.effect.rarity")} htmlFor="ly-rar">
          <Select id="ly-rar" value={selLayer.rarity} onChange={(e) => patchMain(s, { rarity: e.target.value as Rarity })}>
            {(["COMMON", "RARE", "EPIC", "LEGENDARY"] as const).map((x) => (
              <option key={x} value={x}>
                {t(`cosmetics.rarity.${x}`)}
              </option>
            ))}
          </Select>
        </Field>
        {r.asset && MOVABLE.includes(s) ? (
          <>
            <div role="radiogroup" aria-label={t("designer.effect.anchor")} className="flex flex-wrap gap-1">
              {ANCHORS.map((a) => (
                <button
                  key={a}
                  type="button"
                  role="radio"
                  aria-checked={(r.anchor ?? defaultAnchor(s)) === a}
                  onClick={() => patchMain(s, {}, { anchor: a, offset: undefined })}
                  className={cn("rounded-md px-2 py-0.5 text-xs ring-1", (r.anchor ?? defaultAnchor(s)) === a ? "bg-glitch-accent text-glitch-bg ring-glitch-accent" : "text-glitch-muted ring-glitch-border")}
                >
                  {t(`designer.anchor.${a}`)}
                </button>
              ))}
            </div>
            {(["x", "y"] as const).map((axis, i) => (
              <Slider
                key={axis}
                label={t(`designer.effect.offset${axis.toUpperCase()}`)}
                min={-1.5}
                max={1.5}
                step={0.01}
                value={(r.offset ?? [0, 0])[i]!}
                shown={`${Math.round((r.offset ?? [0, 0])[i]! * 100)}%`}
                onChange={(v) => {
                  const next: [number, number] = [...(r.offset ?? [0, 0])];
                  next[i] = v;
                  patchMain(s, {}, { offset: next }, false);
                }}
              />
            ))}
          </>
        ) : null}
        {r.asset ? (
          <>
            <Slider label={t("designer.effect.scale")} min={0.25} max={4} step={0.05} value={r.scale ?? 1} shown={`${(r.scale ?? 1).toFixed(2)}×`} onChange={(v) => patchMain(s, {}, { scale: v }, false)} />
            <Slider label={t("designer.composer.rotate")} min={-180} max={180} step={1} value={r.rotate ?? 0} shown={`${r.rotate ?? 0}°`} onChange={(v) => patchMain(s, {}, { rotate: v }, false)} />
            <Slider label={t("designer.effect.opacity")} min={0.1} max={1} step={0.05} value={r.opacity ?? 1} shown={`${Math.round((r.opacity ?? 1) * 100)}%`} onChange={(v) => patchMain(s, {}, { opacity: v }, false)} />
          </>
        ) : (
          <p className="text-xs text-glitch-muted">{t("designer.composer.sceneOnly")}</p>
        )}
        <ColorRow count={2} colors={r.colors} fallback={colors} label={t("designer.effect.colors")} onChange={(c) => patchMain(s, {}, { colors: c })} />
        {s === "community.entrance" ? <RevealControl render={r} onChange={(p) => patchMain(s, {}, p)} /> : null}
        {s === "community.entrance" ? (
          <fieldset className="space-y-2 rounded-xl bg-glitch-bg/40 p-3 ring-1 ring-amber-400/30">
            <legend className="px-1 text-xs font-semibold text-amber-200">{t("designer.effect.premium")}</legend>
            <div className="flex flex-wrap gap-1">
              {(["", "soft", "strong"] as const).map((v) => (
                <button
                  key={v || "none"}
                  type="button"
                  disabled={selLayer.rarity !== "LEGENDARY"}
                  aria-pressed={(r.shake ?? "") === v}
                  onClick={() => patchMain(s, {}, { shake: v || undefined })}
                  className={cn("rounded-md px-2 py-0.5 text-xs ring-1 disabled:opacity-40", (r.shake ?? "") === v ? "bg-amber-400 text-glitch-bg ring-amber-400" : "text-glitch-muted ring-glitch-border")}
                >
                  {t(`designer.effect.shake_${v || "none"}`)}
                </button>
              ))}
            </div>
            <label className="flex items-center gap-2 text-xs text-glitch-text">
              <input type="checkbox" disabled={selLayer.rarity !== "LEGENDARY"} checked={Boolean(r.cinematic)} onChange={(e) => patchMain(s, {}, { cinematic: e.target.checked || undefined })} className="size-4 accent-amber-400" />
              {t("designer.effect.cinematic")}
            </label>
            <button
              type="button"
              onClick={() =>
                previewTrigger({ kind: "entrance", user_id: me.id, community_id: "preview", render: selLayer.rarity === "LEGENDARY" ? r : { ...r, shake: undefined, cinematic: undefined }, preview_name: me.name, preview_seed: me.seed })
              }
              className={cn(buttonVariants({ size: "sm", variant: "outline" }), "gap-1.5")}
            >
              <Play className="size-3.5" aria-hidden /> {t("designer.effect.playIntro")}
            </button>
          </fieldset>
        ) : null}
      </div>
    );
  } else if (selScene) {
    const s = sel.slot;
    const i = sel.layer;
    const L = selScene;
    const set = (p: Partial<SceneLayer>, record = true) => patchScene(s, i, p, record);
    const sized = L.type !== "sprite" && L.type !== "gradient" && L.type !== "vignette";
    const posX = L.motion ? L.motion.from[0] : L.x;
    const posY = L.motion ? L.motion.from[1] : L.y;
    inspector = (
      <div className="space-y-3 rounded-2xl bg-glitch-surface p-4 ring-1 ring-glitch-border">
        <div className="flex items-center justify-between gap-2">
          <h3 className="text-sm font-semibold text-glitch-text">
            {t(`designer.shape.${L.type}`)} · <span className="text-glitch-muted">{t(`cosmetics.slot.${s}`)}</span>
          </h3>
          <div className="flex gap-1">
            <button type="button" onClick={() => moveScene(-1)} aria-label={t("designer.composer.down")} title={t("designer.composer.down")} className="rounded p-1 text-glitch-muted hover:text-glitch-text">
              <ArrowDown className="size-3.5" aria-hidden />
            </button>
            <button type="button" onClick={() => moveScene(1)} aria-label={t("designer.composer.up")} title={t("designer.composer.up")} className="rounded p-1 text-glitch-muted hover:text-glitch-text">
              <ArrowUp className="size-3.5" aria-hidden />
            </button>
            <button type="button" onClick={duplicate} aria-label={t("designer.composer.duplicate")} title={t("designer.composer.duplicate")} className="rounded p-1 text-glitch-muted hover:text-glitch-text">
              <Copy className="size-3.5" aria-hidden />
            </button>
            <button type="button" onClick={removeSelected} aria-label={t("designer.composer.removeLayer")} title={t("designer.composer.removeLayer")} className="rounded p-1 text-glitch-danger hover:bg-glitch-danger/10">
              <Trash2 className="size-3.5" aria-hidden />
            </button>
          </div>
        </div>
        <div role="radiogroup" aria-label={t("designer.composer.depth")} className="flex gap-1">
          {(["back", "front"] as const).map((z) => (
            <button
              key={z}
              type="button"
              role="radio"
              aria-checked={(L.z ?? "front") === z}
              onClick={() => set({ z })}
              className={cn("flex-1 rounded-md px-2 py-1 text-xs ring-1", (L.z ?? "front") === z ? "bg-glitch-accent text-glitch-bg ring-glitch-accent" : "text-glitch-muted ring-glitch-border")}
            >
              {t(`designer.composer.z_${z}`)}
            </button>
          ))}
        </div>
        {L.type !== "gradient" ? (
          <>
            <Slider label={t("designer.effect.offsetX")} min={-1} max={2} step={0.01} value={posX} shown={`${Math.round(posX * 100)}%`} onChange={(v) => set(L.motion ? { x: v, motion: { ...L.motion, from: [v, L.motion.from[1]] } } : { x: v }, false)} />
            <Slider label={t("designer.effect.offsetY")} min={-1} max={2} step={0.01} value={posY} shown={`${Math.round(posY * 100)}%`} onChange={(v) => set(L.motion ? { y: v, motion: { ...L.motion, from: [L.motion.from[0], v] } } : { y: v }, false)} />
          </>
        ) : null}
        {L.type === "sprite" ? <Slider label={t("designer.effect.scale")} min={0.2} max={6} step={0.05} value={L.scale ?? 1} shown={`${(L.scale ?? 1).toFixed(2)}×`} onChange={(v) => set({ scale: v }, false)} /> : null}
        {sized ? <Slider label={t("designer.composer.size")} min={0.05} max={3} step={0.01} value={L.w ?? 0.6} shown={`${Math.round((L.w ?? 0.6) * 100)}%`} onChange={(v) => set({ w: v }, false)} /> : null}
        {L.type === "sparkles" || L.type === "beam" ? (
          <Slider label={t("designer.composer.height")} min={0.05} max={3} step={0.01} value={L.h ?? (L.type === "beam" ? 0.22 : 1)} shown={`${Math.round((L.h ?? (L.type === "beam" ? 0.22 : 1)) * 100)}%`} onChange={(v) => set({ h: v }, false)} />
        ) : null}
        <Slider label={t("designer.effect.opacity")} min={0.05} max={1} step={0.05} value={L.opacity ?? 1} shown={`${Math.round((L.opacity ?? 1) * 100)}%`} onChange={(v) => set({ opacity: v }, false)} />
        {L.type !== "gradient" && L.type !== "vignette" ? (
          <Slider label={t("designer.composer.rotate")} min={-180} max={180} step={1} value={L.rotate ?? 0} shown={`${L.rotate ?? 0}°`} onChange={(v) => set({ rotate: v }, false)} />
        ) : null}
        {L.type === "gradient" || L.type === "beam" ? (
          <Slider label={t("designer.composer.angle")} min={-180} max={180} step={1} value={L.angle ?? (L.type === "beam" ? -18 : 135)} shown={`${L.angle ?? (L.type === "beam" ? -18 : 135)}°`} onChange={(v) => set({ angle: v }, false)} />
        ) : null}
        {L.type === "rays" || L.type === "sparkles" ? (
          <Slider label={t("designer.composer.count")} min={L.type === "rays" ? 3 : 1} max={L.type === "rays" ? 48 : 80} step={1} value={L.count ?? (L.type === "rays" ? 16 : 30)} shown={`${L.count ?? (L.type === "rays" ? 16 : 30)}`} onChange={(v) => set({ count: v }, false)} />
        ) : null}
        {L.type !== "sprite" && L.type !== "gradient" && L.type !== "sparkles" ? (
          <Slider label={t("designer.composer.softness")} min={0} max={1} step={0.05} value={L.softness ?? 0.5} shown={`${Math.round((L.softness ?? 0.5) * 100)}%`} onChange={(v) => set({ softness: v }, false)} />
        ) : null}
        {L.type !== "sprite" ? <ColorRow count={L.type === "gradient" ? 3 : 2} colors={L.colors} fallback={colors} label={t("designer.effect.colors")} onChange={(c) => set({ colors: c })} /> : null}
        <div className="grid grid-cols-2 gap-2">
          <Field label={t("designer.composer.blend")} htmlFor="sc-blend">
            <Select id="sc-blend" value={L.blend ?? (L.type === "vignette" || L.type === "gradient" ? "normal" : "screen")} onChange={(e) => set({ blend: e.target.value as Blend })}>
              {BLENDS.map((b) => (
                <option key={b} value={b}>
                  {t(`designer.blend.${b}`)}
                </option>
              ))}
            </Select>
          </Field>
          <Field label={t("designer.composer.anim")} htmlFor="sc-anim">
            <Select id="sc-anim" value={L.anim ?? "none"} onChange={(e) => set({ anim: e.target.value as LayerAnim })}>
              {ANIMS.map((a) => (
                <option key={a} value={a}>
                  {t(`designer.anim.${a}`)}
                </option>
              ))}
            </Select>
          </Field>
        </div>
        {L.anim && L.anim !== "none" ? <Slider label={t("designer.composer.speed")} min={0.1} max={5} step={0.1} value={L.speed ?? 1} shown={`${(L.speed ?? 1).toFixed(1)}×`} onChange={(v) => set({ speed: v }, false)} /> : null}
        {L.type === "sprite" ? (
          <label className="flex items-center gap-2 text-xs text-glitch-text">
            <input type="checkbox" checked={Boolean(L.flip)} onChange={(e) => set({ flip: e.target.checked || undefined })} className="size-4 accent-(--glitch-accent)" />
            {t("designer.composer.flip")}
          </label>
        ) : null}
        {L.type !== "gradient" && L.type !== "vignette" ? (
          <fieldset className="space-y-2 rounded-xl bg-glitch-bg/40 p-3 ring-1 ring-glitch-border">
            <legend className="px-1 text-xs font-semibold text-glitch-text">{t("designer.composer.motion")}</legend>
            <label className="flex items-center gap-2 text-xs text-glitch-text">
              <input
                type="checkbox"
                checked={Boolean(L.motion)}
                onChange={(e) =>
                  set({
                    motion: e.target.checked ? { from: [L.x, L.y], to: [clampPos(L.x + 0.35), clampPos(L.y - 0.15)], duration_ms: 3000, easing: "ease-in-out", repeat: "pingpong" } : undefined,
                  })
                }
                className="size-4 accent-(--glitch-accent)"
              />
              {t("designer.composer.motionOn")}
            </label>
            {L.motion ? (
              <>
                <p className="text-[11px] text-glitch-muted">{t("designer.composer.motionHint")}</p>
                <Slider label={t("designer.composer.duration")} min={0.2} max={20} step={0.1} value={L.motion.duration_ms / 1000} shown={`${(L.motion.duration_ms / 1000).toFixed(1)}s`} onChange={(v) => set({ motion: { ...L.motion!, duration_ms: Math.round(v * 1000) } }, false)} />
                <Slider label={t("designer.composer.delay")} min={0} max={10} step={0.1} value={(L.motion.delay_ms ?? 0) / 1000} shown={`${((L.motion.delay_ms ?? 0) / 1000).toFixed(1)}s`} onChange={(v) => set({ motion: { ...L.motion!, delay_ms: Math.round(v * 1000) } }, false)} />
                <div className="grid grid-cols-2 gap-2">
                  <Field label={t("designer.composer.easing")} htmlFor="sc-ease">
                    <Select id="sc-ease" value={L.motion.easing ?? "ease-in-out"} onChange={(e) => set({ motion: { ...L.motion!, easing: e.target.value as NonNullable<SceneLayer["motion"]>["easing"] } })}>
                      {(["linear", "ease-in", "ease-out", "ease-in-out"] as const).map((x) => (
                        <option key={x} value={x}>
                          {t(`designer.easing.${x}`)}
                        </option>
                      ))}
                    </Select>
                  </Field>
                  <Field label={t("designer.composer.repeat")} htmlFor="sc-rep">
                    <Select id="sc-rep" value={L.motion.repeat ?? "loop"} onChange={(e) => set({ motion: { ...L.motion!, repeat: e.target.value as NonNullable<SceneLayer["motion"]>["repeat"] } })}>
                      {(["loop", "pingpong", "once"] as const).map((x) => (
                        <option key={x} value={x}>
                          {t(`designer.repeat.${x}`)}
                        </option>
                      ))}
                    </Select>
                  </Field>
                </div>
              </>
            ) : null}
          </fieldset>
        ) : null}
      </div>
    );
  }

  return (
    <div className="grid gap-5 xl:grid-cols-[270px_minmax(0,1fr)_350px]">
      {/* Left rail: animations, shapes & light, nameplate palettes. */}
      <aside className="flex min-h-0 flex-col gap-2" aria-label={t("designer.composer.library")}>
        <div role="tablist" aria-label={t("designer.composer.library")} className="grid grid-cols-3 gap-1 rounded-lg bg-glitch-surface p-1 ring-1 ring-glitch-border">
          {(
            [
              ["assets", Sparkles, t("designer.composer.railAssets")],
              ["shapes", Shapes, t("designer.composer.railShapes")],
              ["palettes", Palette, t("designer.composer.railPalettes")],
            ] as const
          ).map(([k, Icon, label]) => (
            <button
              key={k}
              type="button"
              role="tab"
              aria-selected={rail === k}
              onClick={() => setRail(k)}
              className={cn("flex items-center justify-center gap-1 rounded-md px-1.5 py-1 text-[11px] font-medium", rail === k ? "bg-glitch-accent text-glitch-bg" : "text-glitch-muted hover:text-glitch-text")}
            >
              <Icon className="size-3.5" aria-hidden /> {label}
            </button>
          ))}
        </div>
        <p className="flex items-center gap-1.5 text-[11px] text-glitch-muted">
          <Hand className="size-3.5 shrink-0" aria-hidden /> {t("designer.composer.dragHint")}
        </p>
        {rail === "assets" ? (
          <AssetList
            armed={armedAsset}
            onArm={(k) => {
              setArmedAsset(k);
              setArmedShape(null);
            }}
          />
        ) : rail === "shapes" ? (
          <ShapeList
            colors={colors}
            armed={armedShape}
            onArm={(id) => {
              setArmedShape(id);
              setArmedAsset(null);
            }}
          />
        ) : (
          <PaletteList onApply={applyPalette} />
        )}
      </aside>

      {/* Stage */}
      <section aria-label={t("designer.composer.stage")} className="min-w-0 space-y-3">
        <div className="flex flex-wrap items-center gap-2">
          <Select value="" onChange={(e) => e.target.value && openPack(e.target.value)} className="w-56" aria-label={t("designer.composer.open")}>
            <option value="">{t("designer.composer.open")}</option>
            {packs.map((s) => (
              <option key={s.slug} value={s.slug}>
                {name(s.name)} · {t(`designer.status.${s.status}`)}
              </option>
            ))}
          </Select>
          <button type="button" onClick={startNew} className={cn(buttonVariants({ size: "sm", variant: "outline" }), "gap-1")}>
            <Plus className="size-4" aria-hidden /> {t("designer.composer.new")}
          </button>
          {packInfo && packStatus ? (
            <span className="flex items-center gap-2" data-testid="pack-lifecycle">
              <StatusPill status={packStatus} />
              {packStatus === "PUBLISHED" ? (
                <button type="button" disabled={lifecycleBusy} onClick={takeOff} className={cn(buttonVariants({ size: "sm", variant: "outline" }), "gap-1")} data-testid="pack-unpublish">
                  {unpublish.isPending ? <Loader2 className="size-4 animate-spin" aria-hidden /> : <EyeOff className="size-4" aria-hidden />}
                  {t("designer.composer.unpublish")}
                </button>
              ) : packStatus === "RETIRED" ? (
                <button type="button" disabled={lifecycleBusy} onClick={takeOff} className={cn(buttonVariants({ size: "sm", variant: "outline" }), "gap-1")} data-testid="pack-reopen">
                  {unpublish.isPending ? <Loader2 className="size-4 animate-spin" aria-hidden /> : <PencilLine className="size-4" aria-hidden />}
                  {t("designer.composer.reopen")}
                </button>
              ) : (
                <button
                  type="button"
                  disabled={lifecycleBusy || !packCol || Boolean(saving)}
                  onClick={putOn}
                  className={cn(buttonVariants({ size: "sm" }), "gap-1 bg-glitch-accent text-glitch-bg hover:bg-glitch-accent/90")}
                  data-testid="pack-publish"
                >
                  {publishCol.isPending ? <Loader2 className="size-4 animate-spin" aria-hidden /> : <Rocket className="size-4" aria-hidden />}
                  {t("designer.composer.publish")}
                </button>
              )}
            </span>
          ) : null}
          <div className="ml-auto flex items-center gap-1">
            <button type="button" onClick={undo} disabled={hist.past.length === 0} aria-label={t("designer.composer.undo")} title={t("designer.composer.undo")} className={cn(buttonVariants({ size: "icon", variant: "outline" }))}>
              <Undo2 className="size-4" aria-hidden />
            </button>
            <button type="button" onClick={redo} disabled={hist.future.length === 0} aria-label={t("designer.composer.redo")} title={t("designer.composer.redo")} className={cn(buttonVariants({ size: "icon", variant: "outline" }))}>
              <Redo2 className="size-4" aria-hidden />
            </button>
            <button type="button" onClick={removeSelected} disabled={!sel} aria-label={t("designer.composer.removeLayer")} title={t("designer.composer.removeLayer")} className={cn(buttonVariants({ size: "icon", variant: "outline" }), "text-glitch-danger")}>
              <Trash2 className="size-4" aria-hidden />
            </button>
          </div>
        </div>
        {armed ? <p className="rounded-lg bg-glitch-accent/10 px-3 py-1.5 text-xs text-glitch-accent">{t("designer.composer.armed")}</p> : null}

        <div
          ref={stageRef}
          onDragOver={onDragOver}
          onDragLeave={() => setHoverZone(null)}
          onDrop={onDrop}
          onPointerDown={onPointerDown}
          onPointerMove={onPointerMove}
          onPointerUp={onPointerUp}
          className={cn(
            "relative touch-none overflow-hidden rounded-3xl px-6 py-14 ring-1 select-none sm:px-14",
            armed && "cursor-crosshair",
            hoverZone === "outside" ? "ring-2 ring-glitch-accent" : "ring-glitch-border",
          )}
          style={{
            background: `radial-gradient(70% 60% at 50% 40%, color-mix(in oklab, ${colors[0]} 28%, transparent), transparent 70%), radial-gradient(60% 50% at 90% 90%, color-mix(in oklab, ${colors[1] ?? colors[0]} 18%, transparent), transparent 70%), #0b0c10`,
          }}
        >
          {sel && box && !armed ? <Gizmo box={box} label={{ scale: t("designer.composer.gizmoScale"), rotate: t("designer.composer.gizmoRotate") }} /> : null}
          {hoverZone ? (
            <span className="pointer-events-none absolute top-3 left-1/2 z-50 -translate-x-1/2 rounded-full bg-glitch-bg/90 px-3 py-1 text-xs font-semibold text-glitch-text ring-1 ring-glitch-accent">
              {t("designer.composer.dropOn", { zone: zoneLabel(hoverZone) })}
            </span>
          ) : null}

          <div className="mx-auto grid max-w-4xl items-start gap-10 lg:grid-cols-[minmax(0,360px)_minmax(0,1fr)]">
            {/* Profile card + everything around it. */}
            <div ref={cardRef} className={cn("relative", ring(["profile.effect", "profile.frame", "outside"]))}>
              <ProfileDecor loadout={look} loop className="w-full">
                <div className="h-28 bg-linear-to-br from-white/15 via-white/5 to-transparent" />
                <div className="-mt-12 px-5 pb-5">
                  <div ref={avatarRef} className={cn("relative inline-flex", ring(["avatar"]))}>
                    <DecoratedAvatar loadout={look} size={88} animate="always">
                      <UserAvatar name={me.name} dicebearSeed={me.seed} size="xl" className="rounded-full ring-[6px] ring-glitch-surface" />
                    </DecoratedAvatar>
                    {handlesFor(["avatar.frame", "avatar.aura"])}
                  </div>
                  <div ref={plateRef} className={cn("relative -mx-2 mt-3", ring(["nameplate.base"]))}>
                    <Nameplate loadout={look} animate="always" className="px-2 py-1.5">
                      <p className="font-display text-2xl font-bold text-glitch-text">{me.name}</p>
                      <p className="text-sm text-glitch-muted">@{slugify(me.name).replace(/-/g, "_")}</p>
                    </Nameplate>
                    {handlesFor(["nameplate.base"])}
                  </div>
                  <p className="mt-4 text-sm text-glitch-muted">{t("designer.composer.bio")}</p>
                  <div className="mt-4 rounded-lg bg-glitch-bg/60 px-3 py-2 text-sm text-glitch-muted ring-1 ring-glitch-border">{t("designer.composer.messageBox", { name: me.name })}</div>
                </div>
              </ProfileDecor>
              {handlesFor(["profile.effect", "profile.frame"])}
            </div>

            <div className="space-y-5">
              <div className={ring(["message.first"])}>
                <p className="mb-1.5 text-[11px] font-semibold tracking-wide text-white/60 uppercase">{t("designer.composer.zone.message.first")}</p>
                <MessagePreview layer={layers["message.first"]} look={look} me={me} hostRef={messageRef} />
              </div>
              <div ref={entranceZoneRef} className={ring(["community.entrance"])}>
                <p className="mb-1.5 text-[11px] font-semibold tracking-wide text-white/60 uppercase">{t("designer.composer.zone.community.entrance")}</p>
                <EntrancePreview layer={layers["community.entrance"]} me={me} hostRef={entranceRef} />
              </div>
              <p className="text-xs text-white/60">{t("designer.composer.stageHint")}</p>
            </div>
          </div>
        </div>
      </section>

      {/* Inspector */}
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
          <div className="grid grid-cols-[1fr_96px] gap-2">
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
          <ul className="max-h-72 space-y-0.5 overflow-y-auto pr-1">
            {SLOT_ORDER.map((slot) => {
              const l = layers[slot];
              const isSel = (k: NonNullable<Sel>) => Boolean(sel && sel.slot === k.slot && sel.layer === k.layer);
              return (
                <li key={slot}>
                  <div className={cn("flex items-center gap-2 rounded-lg px-2 py-1 text-sm ring-1", isSel({ slot, layer: "main" }) ? "bg-glitch-accent/10 ring-glitch-accent" : "ring-transparent hover:bg-glitch-bg/50")}>
                    <button type="button" disabled={!l} onClick={() => setSel({ slot, layer: "main" })} className="flex min-w-0 flex-1 items-center gap-2 text-left disabled:cursor-default">
                      <span className={cn("size-2 shrink-0 rounded-full", l ? "bg-glitch-success" : slot === "community.entrance" ? "bg-amber-400" : "bg-glitch-border")} aria-hidden />
                      <span className={cn("truncate", l ? "text-glitch-text" : "text-glitch-muted")}>{t(`cosmetics.slot.${slot}`)}</span>
                      {l?.itemStatus ? <StatusPill status={l.itemStatus} /> : null}
                    </button>
                    {l ? (
                      <button type="button" onClick={() => removeSlot(slot)} aria-label={t("designer.composer.remove", { slot: t(`cosmetics.slot.${slot}`) })} title={t("designer.composer.remove", { slot: t(`cosmetics.slot.${slot}`) })} className="text-glitch-muted hover:text-glitch-danger">
                        <Trash2 className="size-3.5" aria-hidden />
                      </button>
                    ) : null}
                  </div>
                  {l?.render.scene?.length ? (
                    <ul className="ml-5 border-l border-glitch-border pl-2">
                      {l.render.scene.map((x, i) => (
                        <li key={i}>
                          <button
                            type="button"
                            onClick={() => setSel({ slot, layer: i })}
                            className={cn("flex w-full items-center gap-2 rounded px-1.5 py-0.5 text-left text-xs", isSel({ slot, layer: i }) ? "bg-glitch-accent/10 text-glitch-text" : "text-glitch-muted hover:text-glitch-text")}
                          >
                            <span className="size-2.5 shrink-0 rounded-sm" style={{ background: x.colors?.[0] ?? "#888" }} aria-hidden />
                            {t(`designer.shape.${x.type}`)}
                            {x.motion ? <span className="text-[10px] text-amber-300">A→B</span> : null}
                            <span className="ml-auto text-[10px] uppercase">{t(`designer.composer.z_${x.z ?? "front"}`)}</span>
                          </button>
                        </li>
                      ))}
                    </ul>
                  ) : null}
                </li>
              );
            })}
          </ul>
          {!layers["community.entrance"] ? <p className="text-xs text-amber-200">{t("designer.pack.needsEntrance")}</p> : null}
          <p className="text-[11px] text-glitch-muted">{t("designer.composer.keys")}</p>
        </div>

        {inspector}

        {packStatus === "RETIRED" ? <p className="text-xs text-amber-200">{t("designer.composer.retiredHint")}</p> : null}
        {packStatus === "PUBLISHED" ? <p className="text-xs text-glitch-muted">{t("designer.composer.liveEditHint")}</p> : null}
        <button type="button" disabled={!canSave || packStatus === "RETIRED"} onClick={() => void save()} className={cn(buttonVariants(), "w-full gap-1.5 bg-glitch-accent text-glitch-bg hover:bg-glitch-accent/90")}>
          {saving ? <Loader2 className="size-4 animate-spin" aria-hidden /> : <Save className="size-4" aria-hidden />}
          {saving ?? (packSlug ? t("designer.composer.saveChanges") : t("designer.composer.save"))}
        </button>
        <p className="text-[11px] text-glitch-muted">{t("designer.composer.publishHint")}</p>
      </aside>
    </div>
  );
}
