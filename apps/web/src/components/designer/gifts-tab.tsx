"use client";

import { useRef, useState } from "react";
import { Archive, Clapperboard, FileUp, Gift, ImagePlus, Loader2, Plus, RotateCcw, Save, Send } from "lucide-react";
import { toast } from "sonner";

import { ErrorState } from "@/components/common/states";
import { useBilingual } from "@/components/cosmetics/shop-view";
import { Sprite, useSheet } from "@/components/cosmetics/sprite";
import { isAnimationKey } from "@/components/cosmetics/svga-movie";
import { SvgaGift } from "@/components/live/gift-overlay";
import { BannerDesigner } from "@/components/designer/banner-designer";
import { errorMessage } from "@/components/designer/effects-tab";
import { AssetPicker, AssetTile, Field, Select, StatusPill, prettyKey, useDragOffset } from "@/components/designer/shared";
import { buttonVariants } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Skeleton } from "@/components/ui/skeleton";
import {
  useAnimations,
  useDesignerGiftEffects,
  useUploadAnimation,
  useGiftEffectStatus,
  useSaveGiftEffect,
  type DesignerGiftEffect,
  type GiftEffectDraft,
  type GiftTier,
} from "@/hooks/cosmetics/use-designer";
import { useFormat, useT } from "@/i18n/provider";
import { BffError } from "@/lib/bff/client";
import { pixelScale, placement } from "@/lib/cosmetics/sprite-math";
import { cn } from "@/lib/utils";

const RARITIES = ["COMMON", "RARE", "EPIC", "LEGENDARY"] as const;
const TIERS: GiftTier[] = ["SMALL", "MEDIUM", "LARGE", "EPIC"];
/** Same sizes the live overlay uses per tier. */
const TIER_TARGET: Record<GiftTier, number> = { SMALL: 160, MEDIUM: 220, LARGE: 300, EPIC: 380 };
/** SVGA default height per tier (share of the player), as on the live overlay. */
const TIER_HEIGHT: Record<GiftTier, number> = { SMALL: 35, MEDIUM: 55, LARGE: 75, EPIC: 96 };
const MAX_PRICE = 100000;

function emptyDraft(asset?: string): GiftEffectDraft {
  return { rarity: "RARE", name: { en: "", vi: "" }, render: { asset: asset ?? "" }, price: 25, tier: "MEDIUM", expected_version: 0 };
}

function toDraft(g: DesignerGiftEffect): GiftEffectDraft {
  return { slug: g.slug, rarity: g.rarity, name: g.name, render: g.render, price: g.price, tier: g.tier, expected_version: g.version };
}

/**
 * A mock live player at the overlay's size for the tier. Drag anywhere on it
 * to place the gift (render.offset from the centre, as a fraction of the
 * player); the effect replays where it will appear for viewers.
 */
const clamp = (v: number, lo: number, hi: number) => Math.min(hi, Math.max(lo, v));
const r2 = (v: number) => Math.round(v * 1000) / 1000;
type Corner = "nw" | "ne" | "sw" | "se";

/**
 * Four corner handles around an SVGA gift on the preview player: dragging a
 * corner keeps the opposite one fixed and stretches the box freely (width and
 * height independently); the box and its centre are saved with the gift.
 */
function ResizeFrame({
  host,
  box,
  offset,
  onBox,
}: {
  host: React.RefObject<HTMLDivElement | null>;
  box: [number, number];
  offset: [number, number];
  onBox: (box: [number, number], offset: [number, number]) => void;
}) {
  const t = useT();
  const anchor = useRef<[number, number] | null>(null);
  const cx = 0.5 + offset[0];
  const cy = 0.5 + offset[1];
  const handle = (c: Corner) => ({
    onPointerDown: (e: React.PointerEvent) => {
      e.stopPropagation();
      e.preventDefault(); // no text selection while stretching
      (e.currentTarget as HTMLElement).setPointerCapture(e.pointerId);
      // The opposite corner stays put while this one moves.
      anchor.current = [c.includes("w") ? cx + box[0] / 2 : cx - box[0] / 2, c.includes("n") ? cy + box[1] / 2 : cy - box[1] / 2];
    },
    onPointerMove: (e: React.PointerEvent) => {
      const el = host.current;
      const a = anchor.current;
      if (!el || !a) return;
      const r = el.getBoundingClientRect();
      const px = clamp((e.clientX - r.left) / r.width, -0.25, 1.25);
      const py = clamp((e.clientY - r.top) / r.height, -0.25, 1.25);
      const w = clamp(Math.abs(px - a[0]), 0.05, 1.5);
      const h = clamp(Math.abs(py - a[1]), 0.05, 1.5);
      const ncx = clamp((px + a[0]) / 2, 0, 1);
      const ncy = clamp((py + a[1]) / 2, 0, 1);
      onBox([r2(w), r2(h)], [r2(clamp(ncx - 0.5, -0.5, 0.5)), r2(clamp(ncy - 0.5, -0.5, 0.5))]);
    },
    onPointerUp: () => {
      anchor.current = null;
    },
  });
  const corners: [Corner, string][] = [
    ["nw", "-top-2 -left-2 cursor-nwse-resize"],
    ["ne", "-top-2 -right-2 cursor-nesw-resize"],
    ["sw", "-bottom-2 -left-2 cursor-nesw-resize"],
    ["se", "-right-2 -bottom-2 cursor-nwse-resize"],
  ];
  return (
    <span
      className="pointer-events-none absolute z-20 -translate-x-1/2 -translate-y-1/2 rounded-sm border-2 border-dashed border-amber-300/90"
      style={{ left: `${cx * 100}%`, top: `${cy * 100}%`, width: `${box[0] * 100}%`, height: `${box[1] * 100}%` }}
      data-testid="svga-frame"
    >
      {corners.map(([c, pos]) => (
        <span
          key={c}
          {...handle(c)}
          role="slider"
          aria-label={t("designer.gifts.resizeCorner", { corner: c.toUpperCase() })}
          aria-valuenow={Math.round(box[0] * 100)}
          data-corner={c}
          className={cn("pointer-events-auto absolute size-4 touch-none rounded-sm border-2 border-white bg-amber-400 shadow", pos)}
        />
      ))}
    </span>
  );
}

function GiftStage({
  asset,
  tier,
  replay,
  banner,
  offset,
  onOffset,
  box,
  onBox,
}: {
  asset: string;
  tier: GiftTier;
  replay: number;
  banner: string;
  offset: [number, number];
  onOffset: (o: [number, number]) => void;
  box?: [number, number];
  onBox: (box: [number, number], offset: [number, number]) => void;
}) {
  const t = useT();
  const host = useRef<HTMLDivElement | null>(null);
  const drag = useDragOffset(host, "center", onOffset);
  const svga = isAnimationKey(asset);
  const sheet = useSheet(asset && !svga ? asset : undefined);
  const [doneFor, setDoneFor] = useState(-1);
  const [movie, setMovie] = useState<{ width: number; height: number } | null>(null);
  const pos = placement("center", offset);
  // Before the designer sizes it: the tier height at the movie's aspect on the 9:16 player.
  const h = (TIER_HEIGHT[tier] ?? 60) / 100;
  const effectiveBox: [number, number] = box ?? [movie ? r2(Math.min(1.5, (h * (movie.width / movie.height) * 16) / 9)) : h * 0.8, h];
  return (
    <div
      ref={host}
      className="relative mx-auto aspect-[9/16] w-[min(100%,360px,calc((100dvh-10rem)*9/16))] overflow-hidden rounded-2xl select-none bg-[radial-gradient(120%_90%_at_20%_0%,color-mix(in_oklab,var(--glitch-accent)_25%,transparent),transparent_60%),#05060a] ring-1 ring-glitch-border"
      data-testid="gift-stage"
    >
      {svga ? <SvgaGift asset={asset} tier={tier} offset={offset} box={box} sound loop replay={replay} onReady={setMovie} /> : null}
      {svga ? <ResizeFrame host={host} box={effectiveBox} offset={offset} onBox={onBox} /> : null}
      {asset && sheet && doneFor !== replay ? (
        <span className="absolute -translate-x-1/2 -translate-y-1/2" style={{ left: `${pos.left}%`, top: `${pos.top}%` }} aria-hidden>
          <Sprite key={replay} asset={asset} mode="once" scale={pixelScale(sheet, TIER_TARGET[tier])} onDone={() => setDoneFor(replay)} />
        </span>
      ) : null}
      {/* Where the effect lands, also after the animation ended. */}
      <span
        className="pointer-events-none absolute size-5 -translate-x-1/2 -translate-y-1/2 rounded-full border-2 border-white/80 bg-glitch-accent/40 shadow"
        style={{ left: `${pos.left}%`, top: `${pos.top}%` }}
        aria-hidden
      />
      <div {...drag} className="absolute inset-0 z-10 cursor-crosshair touch-none" role="application" aria-label={t("designer.gifts.dragHint")} />
      <p className="absolute bottom-3 left-3 max-w-[80%] truncate rounded-full bg-black/60 px-3 py-1 text-xs font-medium text-white ring-1 ring-white/15">
        <Gift className="mr-1 inline size-3.5 align-[-2px]" aria-hidden /> {banner}
      </p>
    </div>
  );
}

function PositionSlider({ label, value, onChange }: { label: string; value: number; onChange: (v: number) => void }) {
  return (
    <>
      <span>{label}</span>
      <input
        type="range"
        min={-50}
        max={50}
        step={1}
        value={Math.round(value * 100)}
        aria-label={label}
        onChange={(e) => onChange(Number(e.target.value) / 100)}
        className="accent-glitch-accent"
      />
      <span className="w-10 text-right tabular-nums">{Math.round(value * 100)}%</span>
    </>
  );
}

/**
 * Live gifts (GL-ADR-042): a designer makes a gift effect from the library or
 * a bundled PVFX sheet, sets its price in simulated Flares credits and its
 * size tier, previews it as viewers will see it, then publishes. Commerce
 * offers it in the gift tray within a minute; editing a published effect
 * makes a new revision (gifts already sent keep theirs).
 */
export function GiftsTab({ me }: { me: { name: string } }) {
  const t = useT();
  const fmt = useFormat();
  const name = useBilingual();
  const list = useDesignerGiftEffects();
  const save = useSaveGiftEffect();
  const status = useGiftEffectStatus();
  const [draft, setDraft] = useState<GiftEffectDraft>(() => emptyDraft());
  const [picker, setPicker] = useState(false);
  const [replay, setReplay] = useState(1);
  const animations = useAnimations();
  const upload = useUploadAnimation();
  const svgaInput = useRef<HTMLInputElement | null>(null);
  const [svgaLicense, setSvgaLicense] = useState("OWN");
  const [svgaAttribution, setSvgaAttribution] = useState("");

  const set = (patch: Partial<GiftEffectDraft>) => setDraft((d) => ({ ...d, ...patch }));
  const editing = draft.slug ? list.data?.items.find((g) => g.slug === draft.slug) : undefined;
  const priceOk = Number.isInteger(draft.price) && draft.price >= 1 && draft.price <= MAX_PRICE;
  const ready = Boolean(draft.render.asset && draft.name.en.trim() && draft.name.vi.trim() && priceOk);
  const busy = save.isPending || status.isPending;

  const submit = () =>
    save.mutate(draft, {
      onSuccess: (g) => {
        setDraft(toDraft(g));
        setReplay((n) => n + 1);
        toast.success(g.revision > 1 && g.status !== "DRAFT" ? t("designer.gifts.savedRevision", { n: g.revision }) : t("designer.gifts.saved"));
      },
      onError: (e) => toast.error(errorMessage(t, e)),
    });
  const move = (action: "publish" | "retire") =>
    editing &&
    status.mutate(
      { slug: editing.slug, action, expected_version: editing.version },
      {
        onSuccess: (g) => {
          setDraft(toDraft(g));
          toast.success(action === "publish" ? t("designer.gifts.published") : t("designer.gifts.retired"));
        },
        onError: (e) => toast.error(errorMessage(t, e)),
      },
    );

  return (
    <div className="grid gap-6 xl:grid-cols-[300px_minmax(0,1fr)]">
      <aside className="space-y-3" aria-label={t("designer.gifts.list")}>
        <button type="button" onClick={() => setDraft(emptyDraft())} className={cn(buttonVariants({ size: "sm" }), "w-full gap-1")}>
          <Plus className="size-4" aria-hidden /> {t("designer.gifts.new")}
        </button>
        {list.isPending ? (
          <Skeleton className="h-40 w-full" />
        ) : list.isError ? (
          <ErrorState compact onRetry={() => void list.refetch()} />
        ) : list.data.items.length === 0 ? (
          <p className="rounded-xl bg-glitch-surface p-4 text-sm text-glitch-muted ring-1 ring-glitch-border">{t("designer.gifts.none")}</p>
        ) : (
          <ul className="max-h-[70vh] space-y-1.5 overflow-y-auto pr-1" data-testid="designer-gift-list">
            {list.data.items.map((g) => (
              <li key={g.slug}>
                <button
                  type="button"
                  onClick={() => setDraft(toDraft(g))}
                  aria-pressed={draft.slug === g.slug}
                  className={cn(
                    "flex w-full items-center gap-3 rounded-xl p-2 text-left ring-1 transition focus-visible:ring-2 focus-visible:ring-glitch-accent focus-visible:outline-none",
                    draft.slug === g.slug ? "bg-glitch-accent/10 ring-glitch-accent" : "bg-glitch-surface ring-glitch-border hover:ring-glitch-accent/40",
                  )}
                >
                  <span className="w-16 shrink-0">
                    {isAnimationKey(g.render.asset) ? (
                      <span className="grid aspect-square place-items-center rounded-lg bg-glitch-bg ring-1 ring-glitch-border">
                        <Clapperboard className="size-6 text-amber-300" aria-hidden />
                      </span>
                    ) : (
                      <AssetTile assetKey={g.render.asset} label="" />
                    )}
                  </span>
                  <span className="min-w-0 flex-1">
                    <span className="block truncate text-sm font-semibold text-glitch-text">{name(g.name)}</span>
                    <span className="block truncate text-[11px] text-glitch-muted">
                      {t("designer.gifts.priceShort", { n: fmt.number(g.price) })} · {t(`designer.gifts.tier.${g.tier}`)}
                    </span>
                    <span className="mt-1 inline-block">
                      <StatusPill status={g.status} />
                    </span>
                  </span>
                </button>
              </li>
            ))}
          </ul>
        )}
      </aside>

      <section className="grid gap-6 lg:grid-cols-[minmax(0,1fr)_360px]" aria-label={t("designer.gifts.editor")}>
        <div className="space-y-3">
          {draft.render.asset ? (
            <GiftStage
              asset={draft.render.asset}
              tier={draft.tier}
              offset={draft.render.offset ?? [0, 0]}
              onOffset={(o) => set({ render: { ...draft.render, anchor: undefined, offset: o[0] || o[1] ? o : undefined } })}
              box={draft.render.box}
              onBox={(box, o) => set({ render: { ...draft.render, anchor: undefined, box, offset: o[0] || o[1] ? o : undefined } })}
              replay={replay}
              banner={t("live.flares.sentBy", { name: me.name, qty: 1, gift: name(draft.name) || t("designer.gifts.untitled") })}
            />
          ) : (
            <button
              type="button"
              onClick={() => setPicker(true)}
              className="mx-auto grid aspect-[9/16] w-[min(100%,360px,calc((100dvh-10rem)*9/16))] place-items-center rounded-2xl border-2 border-dashed border-glitch-border text-glitch-muted hover:border-glitch-accent/60 hover:text-glitch-text"
            >
              <span className="flex flex-col items-center gap-2 text-sm">
                <ImagePlus className="size-8" aria-hidden />
                {t("designer.effect.pickFirst")}
              </span>
            </button>
          )}
          <button type="button" onClick={() => setReplay((n) => n + 1)} disabled={!draft.render.asset} className={cn(buttonVariants({ size: "sm", variant: "outline" }), "gap-1.5")}>
            <RotateCcw className="size-3.5" aria-hidden /> {t("cosmetics.replay")}
          </button>
          <p className="text-xs text-glitch-muted">{t("designer.gifts.note")}</p>
          {editing && editing.status !== "DRAFT" ? (
            <p className="rounded-lg bg-amber-500/10 px-3 py-2 text-xs text-amber-200">{t("designer.gifts.publishedNote")}</p>
          ) : null}
        </div>

        <div className="space-y-4 rounded-2xl bg-glitch-surface p-4 ring-1 ring-glitch-border">
          <div className="flex items-center justify-between gap-2">
            <h3 className="font-display text-lg font-semibold text-glitch-text">{draft.slug ? t("designer.gifts.edit") : t("designer.gifts.new")}</h3>
            {editing ? <StatusPill status={editing.status} /> : null}
          </div>
          {/* Actions first: toasts (bottom-right) never cover them. */}
          <div className="flex flex-wrap gap-2">
            <button type="button" onClick={submit} disabled={!ready || busy} className={cn(buttonVariants({ size: "sm" }), "gap-1.5")}>
              {save.isPending ? <Loader2 className="size-4 motion-safe:animate-spin" aria-hidden /> : <Save className="size-4" aria-hidden />}
              {t("designer.gifts.save")}
            </button>
            {editing && (editing.status === "DRAFT" || editing.status === "RETIRED") ? (
              <button type="button" onClick={() => move("publish")} disabled={busy} className={cn(buttonVariants({ size: "sm", variant: "outline" }), "gap-1.5")}>
                <Send className="size-4" aria-hidden /> {t("designer.gifts.publish")}
              </button>
            ) : null}
            {editing?.status === "PUBLISHED" ? (
              <button type="button" onClick={() => move("retire")} disabled={busy} className={cn(buttonVariants({ size: "sm", variant: "ghost" }), "gap-1.5")}>
                <Archive className="size-4" aria-hidden /> {t("designer.gifts.retire")}
              </button>
            ) : null}
          </div>
          <Field label={t("designer.effect.asset")}>
            <button type="button" onClick={() => setPicker(true)} className={cn(buttonVariants({ variant: "outline", size: "sm" }), "w-full justify-start gap-2 truncate")}>
              <ImagePlus className="size-4 shrink-0" aria-hidden />
              <span className="truncate">
                {draft.render.asset
                  ? draft.render.asset.startsWith("pvfx/")
                    ? prettyKey(draft.render.asset)
                    : isAnimationKey(draft.render.asset)
                      ? (animations.data?.items.find((a) => a.key === draft.render.asset)?.name ?? "Animation")
                      : t("designer.effect.uploadedAsset")
                  : t("designer.effect.chooseAsset")}
              </span>
            </button>
          </Field>
          <Field label={t("designer.gifts.svga")} hint={t("designer.gifts.svgaHint")}>
            <div className="space-y-2">
              <div className="flex flex-wrap items-center gap-2">
                <Select value={svgaLicense} onChange={(e) => setSvgaLicense(e.target.value)} aria-label={t("designer.import.license")} className="h-8 w-auto text-xs">
                  {["OWN", "LICENSED", "CC-BY", "CC0"].map((l) => (
                    <option key={l} value={l}>
                      {l}
                    </option>
                  ))}
                </Select>
                {svgaLicense === "LICENSED" || svgaLicense === "CC-BY" ? (
                  <Input value={svgaAttribution} maxLength={200} onChange={(e) => setSvgaAttribution(e.target.value)} placeholder={t("designer.import.attributionPh")} className="h-8 flex-1 text-xs" />
                ) : null}
                <input
                  ref={svgaInput}
                  type="file"
                  accept=".svga,.webm,video/webm"
                  className="hidden"
                  data-testid="svga-input"
                  onChange={(e) => {
                    const file = e.target.files?.[0];
                    e.target.value = "";
                    if (!file) return;
                    upload.mutate(
                      { file, name: file.name.replace(/\.(svga|webm)$/i, "").slice(0, 40) || "Gift", license: svgaLicense, attribution: svgaAttribution },
                      {
                        onSuccess: (a) => {
                          set({ render: { ...draft.render, asset: a.key } });
                          setReplay((n) => n + 1);
                          toast.success(t("designer.gifts.svgaUploaded", { name: a.name, w: a.width, h: a.height, s: (a.duration_ms / 1000).toFixed(1) }));
                        },
                        onError: (err) => toast.error(err instanceof BffError && err.message ? err.message : t("designer.errors.generic")),
                      },
                    );
                  }}
                />
                <button type="button" disabled={upload.isPending} onClick={() => svgaInput.current?.click()} className={cn(buttonVariants({ variant: "outline", size: "sm" }), "gap-1.5")}>
                  {upload.isPending ? <Loader2 className="size-4 motion-safe:animate-spin" aria-hidden /> : <FileUp className="size-4" aria-hidden />}
                  {t("designer.gifts.svgaUpload")}
                </button>
              </div>
              {animations.data?.items.length ? (
                <div className="flex flex-wrap gap-1.5" role="radiogroup" aria-label={t("designer.gifts.svga")}>
                  {animations.data.items.map((a) => (
                    <button
                      key={a.id}
                      type="button"
                      role="radio"
                      aria-checked={draft.render.asset === a.key}
                      onClick={() => {
                        set({ render: { ...draft.render, asset: a.key } });
                        setReplay((n) => n + 1);
                      }}
                      className={cn(
                        "inline-flex items-center gap-1 rounded-md px-2 py-1 text-[11px] ring-1",
                        draft.render.asset === a.key ? "bg-amber-400/15 text-amber-200 ring-amber-400/60" : "text-glitch-muted ring-glitch-border hover:text-glitch-text",
                      )}
                    >
                      <Clapperboard className="size-3" aria-hidden /> {a.name} · {a.format === "VIDEO" ? "WebM" : "SVGA"} · {(a.duration_ms / 1000).toFixed(1)}s
                    </button>
                  ))}
                </div>
              ) : null}
            </div>
          </Field>
          <div className="grid grid-cols-2 gap-3">
            <Field label={t("designer.nameEn")} htmlFor="gift-name-en">
              <Input id="gift-name-en" value={draft.name.en} maxLength={40} onChange={(e) => set({ name: { ...draft.name, en: e.target.value } })} />
            </Field>
            <Field label={t("designer.nameVi")} htmlFor="gift-name-vi">
              <Input id="gift-name-vi" value={draft.name.vi} maxLength={40} onChange={(e) => set({ name: { ...draft.name, vi: e.target.value } })} />
            </Field>
          </div>
          <div className="grid grid-cols-2 gap-3">
            <Field label={t("designer.gifts.price")} htmlFor="gift-price" hint={priceOk ? t("designer.gifts.priceHint") : t("designer.gifts.priceRange", { max: fmt.number(MAX_PRICE) })}>
              <Input
                id="gift-price"
                type="number"
                inputMode="numeric"
                min={1}
                max={MAX_PRICE}
                step={1}
                value={Number.isFinite(draft.price) ? draft.price : ""}
                aria-invalid={!priceOk}
                onChange={(e) => set({ price: e.target.value === "" ? Number.NaN : Math.trunc(Number(e.target.value)) })}
              />
            </Field>
            <Field label={t("designer.gifts.tierLabel")} htmlFor="gift-tier" hint={t("designer.gifts.tierHint")}>
              <Select id="gift-tier" value={draft.tier} onChange={(e) => set({ tier: e.target.value as GiftTier })}>
                {TIERS.map((x) => (
                  <option key={x} value={x}>
                    {t(`designer.gifts.tier.${x}`)}
                  </option>
                ))}
              </Select>
            </Field>
          </div>
          <Field label={t("designer.gifts.position")} hint={t("designer.gifts.positionHint")}>
            <div className="grid grid-cols-[auto_1fr_auto] items-center gap-x-2 gap-y-1.5 text-xs text-glitch-muted">
              {(["x", "y"] as const).map((axis, i) => (
                <PositionSlider
                  key={axis}
                  label={t(`designer.gifts.${axis}`)}
                  value={(draft.render.offset ?? [0, 0])[i]}
                  onChange={(v) => {
                    const o: [number, number] = [...(draft.render.offset ?? [0, 0])] as [number, number];
                    o[i] = v;
                    set({ render: { ...draft.render, anchor: undefined, offset: o[0] || o[1] ? o : undefined } });
                  }}
                />
              ))}
            </div>
            <button
              type="button"
              onClick={() => set({ render: { ...draft.render, anchor: undefined, offset: undefined } })}
              className={cn(buttonVariants({ size: "sm", variant: "ghost" }), "mt-1 h-7 px-2 text-xs")}
            >
              {t("designer.gifts.center")}
            </button>
            {isAnimationKey(draft.render.asset) ? (
              <button
                type="button"
                onClick={() => set({ render: { ...draft.render, box: undefined } })}
                className={cn(buttonVariants({ size: "sm", variant: "ghost" }), "mt-1 h-7 px-2 text-xs")}
                data-testid="svga-reset-size"
              >
                {t("designer.gifts.resetSize")}
                {draft.render.box ? ` · ${Math.round(draft.render.box[0] * 100)}% × ${Math.round(draft.render.box[1] * 100)}%` : ""}
              </button>
            ) : null}
          </Field>
          <Field label={t("designer.effect.rarity")} htmlFor="gift-rarity">
            <Select
              id="gift-rarity"
              value={draft.rarity}
              onChange={(e) => {
                const rarity = e.target.value as GiftEffectDraft["rarity"];
                // Only a LEGENDARY gift is announced with a banner.
                set({ rarity, render: rarity === "LEGENDARY" ? draft.render : { ...draft.render, banner: undefined } });
              }}
            >
              {RARITIES.map((r) => (
                <option key={r} value={r}>
                  {t(`cosmetics.rarity.${r}`)}
                </option>
              ))}
            </Select>
          </Field>
        </div>
        {draft.rarity === "LEGENDARY" ? (
          <section className="space-y-2 rounded-2xl bg-glitch-surface p-4 ring-1 ring-glitch-border lg:col-span-2" aria-label={t("designer.banner.title")}>
            <h3 className="font-display text-base font-semibold text-glitch-text">{t("designer.banner.title")}</h3>
            <BannerDesigner
              value={draft.render.banner}
              onChange={(banner) => set({ render: { ...draft.render, banner } })}
              animations={animations.data?.items ?? []}
              sample={
                <>
                  <span className="legendary-name">{me.name}</span> <span className="text-white/90">{t("live.legendary.sent")}</span>{" "}
                  <span className="legendary-gift">{name(draft.name) || t("designer.gifts.untitled")}</span>
                </>
              }
            />
          </section>
        ) : null}
      </section>
      <AssetPicker open={picker} onOpenChange={setPicker} value={draft.render.asset} onPick={(key) => set({ render: { ...draft.render, asset: key } })} />
    </div>
  );
}
