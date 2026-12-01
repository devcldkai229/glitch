"use client";

import { useRef, useState } from "react";
import { Clapperboard, RotateCcw } from "lucide-react";

import { BannerArt, BannerLine, DEFAULT_BANNER, rectStyle } from "@/components/live/banner-layout";
import { buttonVariants } from "@/components/ui/button";
import type { Animation } from "@/hooks/cosmetics/use-designer";
import { useT } from "@/i18n/provider";
import type { GiftBanner, Rect } from "@/lib/cosmetics/types";
import { cn } from "@/lib/utils";

const clamp = (v: number, lo: number, hi: number) => Math.min(hi, Math.max(lo, v));
const r3 = (v: number) => Math.round(v * 1000) / 1000;
type Corner = "nw" | "ne" | "sw" | "se";
/** Smallest rect, as in the server's check (cosmetics.Banner). */
const MIN_W = 0.05;
const MIN_H = 0.03;

/**
 * A movable, resizable rect inside `host`: drag the body to move it, drag a
 * corner to stretch it (the opposite corner stays put). Values are fractions
 * of the host and stay inside it.
 */
export function RectHandles({
  host,
  rect,
  onRect,
  label,
  tone,
  testId,
  children,
}: {
  host: React.RefObject<HTMLElement | null>;
  rect: Rect;
  onRect: (r: Rect) => void;
  label: string;
  tone: "amber" | "sky";
  testId: string;
  children?: React.ReactNode;
}) {
  const t = useT();
  const start = useRef<{ mode: "move" | Corner; px: number; py: number; rect: Rect } | null>(null);
  const point = (e: React.PointerEvent) => {
    const r = host.current?.getBoundingClientRect();
    if (!r || r.width === 0 || r.height === 0) return null;
    return [(e.clientX - r.left) / r.width, (e.clientY - r.top) / r.height] as const;
  };
  // The grabbed part is read from the element (data-corner), so handlers are plain functions.
  const down = (e: React.PointerEvent<HTMLElement>) => {
    const p = point(e);
    if (!p) return;
    e.stopPropagation();
    e.preventDefault();
    e.currentTarget.setPointerCapture(e.pointerId);
    const mode = (e.currentTarget.dataset.corner as Corner | undefined) ?? "move";
    start.current = { mode, px: p[0], py: p[1], rect };
  };
  const move = (e: React.PointerEvent) => {
    const s = start.current;
    const p = point(e);
    if (!s || !p) return;
    const [x, y, w, h] = s.rect;
    if (s.mode === "move") {
      const nx = clamp(x + p[0] - s.px, 0, 1 - w);
      const ny = clamp(y + p[1] - s.py, 0, 1 - h);
      onRect([r3(nx), r3(ny), w, h]);
      return;
    }
    // The opposite corner is fixed; this one follows the pointer, inside the host.
    const ax = s.mode.includes("w") ? x + w : x;
    const ay = s.mode.includes("n") ? y + h : y;
    const px = clamp(p[0], 0, 1);
    const py = clamp(p[1], 0, 1);
    let nx = Math.min(px, ax);
    let ny = Math.min(py, ay);
    let nw = Math.abs(px - ax);
    let nh = Math.abs(py - ay);
    if (nw < MIN_W) {
      nw = MIN_W;
      nx = s.mode.includes("w") ? ax - MIN_W : ax;
    }
    if (nh < MIN_H) {
      nh = MIN_H;
      ny = s.mode.includes("n") ? ay - MIN_H : ay;
    }
    nx = clamp(nx, 0, 1 - nw);
    ny = clamp(ny, 0, 1 - nh);
    onRect([r3(nx), r3(ny), r3(nw), r3(nh)]);
  };
  const up = () => {
    start.current = null;
  };
  const nudge = (e: React.KeyboardEvent) => {
    const step = e.shiftKey ? 0.01 : 0.002;
    const [x, y, w, h] = rect;
    const d: Record<string, [number, number]> = { ArrowLeft: [-step, 0], ArrowRight: [step, 0], ArrowUp: [0, -step], ArrowDown: [0, step] };
    const m = d[e.key];
    if (!m) return;
    e.preventDefault();
    onRect([r3(clamp(x + m[0], 0, 1 - w)), r3(clamp(y + m[1], 0, 1 - h)), w, h]);
  };
  const corners: [Corner, string][] = [
    ["nw", "-top-1.5 -left-1.5 cursor-nwse-resize"],
    ["ne", "-top-1.5 -right-1.5 cursor-nesw-resize"],
    ["sw", "-bottom-1.5 -left-1.5 cursor-nesw-resize"],
    ["se", "-right-1.5 -bottom-1.5 cursor-nwse-resize"],
  ];
  const ring = tone === "amber" ? "border-amber-300/90" : "border-sky-300/90";
  const dot = tone === "amber" ? "bg-amber-400" : "bg-sky-400";
  return (
    <div
      role="group"
      aria-label={label}
      tabIndex={0}
      onKeyDown={nudge}
      onPointerDown={down}
      onPointerMove={move}
      onPointerUp={up}
      onPointerCancel={up}
      className={cn("absolute cursor-move touch-none rounded-sm border-2 border-dashed outline-none focus-visible:ring-2 focus-visible:ring-glitch-accent", ring)}
      style={rectStyle(rect)}
      data-testid={testId}
    >
      {children}
      {corners.map(([c, pos]) => (
        <span
          key={c}
          onPointerDown={down}
          onPointerMove={move}
          onPointerUp={up}
          onPointerCancel={up}
          role="slider"
          aria-label={t("designer.banner.corner", { what: label, corner: c.toUpperCase() })}
          aria-valuenow={Math.round(rect[2] * 100)}
          data-corner={c}
          className={cn("absolute z-10 size-3.5 touch-none rounded-sm border-2 border-white shadow", dot, pos)}
        />
      ))}
    </div>
  );
}

/**
 * Banner of a LEGENDARY gift (Designer Studio): on a mock vertical live, drag
 * the banner to place it and its corners to size it; inside it, drag the
 * text box the same way; pick the artwork (default or an uploaded SVGA /
 * WebM) and the text size. Viewers of every live see exactly this layout.
 */
export function BannerDesigner({
  value,
  onChange,
  animations,
  sample,
}: {
  value?: GiftBanner;
  onChange: (b: GiftBanner | undefined) => void;
  animations: Animation[];
  sample: React.ReactNode;
}) {
  const t = useT();
  const stage = useRef<HTMLDivElement | null>(null);
  const banner = useRef<HTMLDivElement | null>(null);
  const spec = value ?? DEFAULT_BANNER;
  const [running, setRunning] = useState(false);
  const set = (patch: Partial<GiftBanner>) => onChange({ ...spec, ...patch });
  return (
    <div className="space-y-3" data-testid="banner-designer">
      <div className="grid gap-4 md:grid-cols-[minmax(0,240px)_minmax(0,1fr)]">
        <div
          ref={stage}
          className="relative mx-auto aspect-[9/16] w-full max-w-[240px] overflow-hidden rounded-2xl bg-[radial-gradient(120%_80%_at_30%_10%,color-mix(in_oklab,var(--glitch-accent)_25%,transparent),transparent_60%),#05060a] ring-1 ring-glitch-border select-none"
          data-testid="banner-stage"
        >
          <span className="absolute inset-x-0 bottom-0 h-1/3 bg-gradient-to-t from-black/60 to-transparent" aria-hidden />
          <RectHandles host={stage} rect={spec.box} onRect={(box) => set({ box })} label={t("designer.banner.box")} tone="amber" testId="banner-box">
            <div ref={banner} className="pointer-events-none absolute inset-0">
              <BannerArt asset={spec.asset} />
              <BannerLine spec={spec} running={running}>
                {sample}
              </BannerLine>
            </div>
            <div className="absolute inset-0">
              <RectHandles host={banner} rect={spec.text} onRect={(text) => set({ text })} label={t("designer.banner.text")} tone="sky" testId="banner-text" />
            </div>
          </RectHandles>
        </div>
        <div className="space-y-3 text-sm">
          <p className="text-xs text-glitch-muted">{t("designer.banner.hint")}</p>
          <div className="space-y-1.5">
            <span className="text-xs font-medium text-glitch-text">{t("designer.banner.art")}</span>
            <div className="flex flex-wrap gap-1.5" role="radiogroup" aria-label={t("designer.banner.art")}>
              <button
                type="button"
                role="radio"
                aria-checked={!spec.asset}
                onClick={() => set({ asset: undefined })}
                className={cn("rounded-md px-2 py-1 text-[11px] ring-1", !spec.asset ? "bg-amber-400/15 text-amber-200 ring-amber-400/60" : "text-glitch-muted ring-glitch-border hover:text-glitch-text")}
              >
                {t("designer.banner.defaultArt")}
              </button>
              {animations.map((a) => (
                <button
                  key={a.id}
                  type="button"
                  role="radio"
                  aria-checked={spec.asset === a.key}
                  onClick={() => set({ asset: a.key })}
                  className={cn(
                    "inline-flex items-center gap-1 rounded-md px-2 py-1 text-[11px] ring-1",
                    spec.asset === a.key ? "bg-amber-400/15 text-amber-200 ring-amber-400/60" : "text-glitch-muted ring-glitch-border hover:text-glitch-text",
                  )}
                >
                  <Clapperboard className="size-3" aria-hidden /> {a.name}
                </button>
              ))}
            </div>
            <p className="text-[11px] text-glitch-muted">{t("designer.banner.artHint")}</p>
          </div>
          <label className="grid grid-cols-[auto_1fr_auto] items-center gap-2 text-xs text-glitch-muted">
            {t("designer.banner.font")}
            <input
              type="range"
              min={50}
              max={200}
              step={5}
              value={Math.round((spec.font || 1) * 100)}
              onChange={(e) => set({ font: Number(e.target.value) / 100 })}
              className="accent-glitch-accent"
              data-testid="banner-font"
            />
            <span className="w-10 text-right tabular-nums">{Math.round((spec.font || 1) * 100)}%</span>
          </label>
          <dl className="grid grid-cols-[auto_1fr] gap-x-3 gap-y-1 text-[11px] text-glitch-muted tabular-nums">
            <dt>{t("designer.banner.box")}</dt>
            <dd data-testid="banner-box-value">{spec.box.map((v) => Math.round(v * 100)).join(" · ")}%</dd>
            <dt>{t("designer.banner.text")}</dt>
            <dd>{spec.text.map((v) => Math.round(v * 100)).join(" · ")}%</dd>
          </dl>
          <div className="flex flex-wrap gap-2">
            <button type="button" onClick={() => setRunning((r) => !r)} className={cn(buttonVariants({ size: "sm", variant: "outline" }), "h-8 text-xs")}>
              {running ? t("designer.banner.stop") : t("designer.banner.play")}
            </button>
            <button type="button" onClick={() => onChange(undefined)} className={cn(buttonVariants({ size: "sm", variant: "ghost" }), "h-8 gap-1 text-xs")}>
              <RotateCcw className="size-3.5" aria-hidden /> {t("designer.banner.reset")}
            </button>
          </div>
        </div>
      </div>
    </div>
  );
}
