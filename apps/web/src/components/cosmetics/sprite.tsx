"use client";

import { useEffect, useRef, useState, type CSSProperties } from "react";

import { useMotionBudget } from "@/hooks/use-motion-budget";
import { assetBase, frameAt, staticFrame, type Sheet } from "@/lib/cosmetics/sprite-math";

type Loaded = { sheet: Sheet; img: HTMLImageElement };

const cache = new Map<string, Promise<Loaded | null>>();

/** Loads sheet.json + sheet.png once per asset key (bundled, CC0, verified at import). */
export function loadSprite(key: string): Promise<Loaded | null> {
  const hit = cache.get(key);
  if (hit) return hit;
  const base = assetBase(key);
  const p: Promise<Loaded | null> = !base
    ? Promise.resolve(null)
    : fetch(`${base}/sheet.json`)
        .then((r) => (r.ok ? (r.json() as Promise<Sheet>) : null))
        .then(
          (sheet) =>
            new Promise<Loaded | null>((resolve) => {
              if (!sheet) return resolve(null);
              const img = new Image();
              img.decoding = "async";
              img.onload = () => resolve({ sheet, img });
              img.onerror = () => resolve(null);
              img.src = `${base}/sheet.png`;
            }),
        )
        .catch(() => null);
  cache.set(key, p);
  return p;
}

/* One shared animation clock for every sprite on the page. */
type Tick = (now: number) => void;
const ticks = new Set<Tick>();
let raf = 0;
function loop(now: number) {
  ticks.forEach((t) => t(now));
  raf = ticks.size > 0 ? requestAnimationFrame(loop) : 0;
}
function subscribe(t: Tick): () => void {
  ticks.add(t);
  if (!raf) raf = requestAnimationFrame(loop);
  return () => {
    ticks.delete(t);
    if (ticks.size === 0 && raf) {
      cancelAnimationFrame(raf);
      raf = 0;
    }
  };
}

export type SpriteMode = "loop" | "once" | "static";

/**
 * Draws a PVFX sprite on a canvas at an integer pixel scale (crisp pixel art).
 * - `mode`: loop forever, play once (then `onDone`), or one still frame.
 * - `tile`: repeat the frame across the element's box (nameplates, profile weather).
 * Pauses offscreen; shows a still frame when the motion budget is minimal
 * (reduced motion, a live call, hidden tab).
 */
export function Sprite({
  asset,
  mode = "loop",
  scale = 1,
  tile = false,
  opacity,
  className,
  style,
  onDone,
}: {
  asset: string;
  mode?: SpriteMode;
  scale?: number;
  tile?: boolean;
  opacity?: number;
  className?: string;
  style?: CSSProperties;
  onDone?: () => void;
}) {
  const ref = useRef<HTMLCanvasElement>(null);
  const [loaded, setLoaded] = useState<Loaded | null>(null);
  const [visible, setVisible] = useState(true);
  const budget = useMotionBudget();
  const doneRef = useRef(onDone);
  useEffect(() => {
    doneRef.current = onDone;
  }, [onDone]);

  useEffect(() => {
    let live = true;
    void loadSprite(asset).then((l) => {
      if (live) setLoaded(l);
      if (!l && live) doneRef.current?.();
    });
    return () => {
      live = false;
    };
  }, [asset]);

  useEffect(() => {
    const el = ref.current;
    if (!el || typeof IntersectionObserver === "undefined") return;
    const io = new IntersectionObserver((e) => setVisible(e.some((x) => x.isIntersecting)), { rootMargin: "64px" });
    io.observe(el);
    return () => io.disconnect();
  }, []);

  useEffect(() => {
    const canvas = ref.current;
    if (!canvas || !loaded) return;
    const { sheet, img } = loaded;
    const ctx = canvas.getContext("2d");
    if (!ctx) return;
    const dpr = Math.min(2, window.devicePixelRatio || 1);
    const fw = sheet.w * scale;
    const fh = sheet.h * scale;

    const size = () => {
      if (tile) {
        const box = canvas.parentElement?.getBoundingClientRect();
        const w = Math.max(1, Math.round(box?.width ?? fw));
        const h = Math.max(1, Math.round(box?.height ?? fh));
        canvas.width = Math.round(w * dpr);
        canvas.height = Math.round(h * dpr);
        canvas.style.width = `${w}px`;
        canvas.style.height = `${h}px`;
      } else {
        canvas.width = Math.round(fw * dpr);
        canvas.height = Math.round(fh * dpr);
        canvas.style.width = `${fw}px`;
        canvas.style.height = `${fh}px`;
      }
    };
    const draw = (index: number) => {
      const f = sheet.frames[index];
      if (!f) return;
      ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
      ctx.imageSmoothingEnabled = false;
      ctx.clearRect(0, 0, canvas.width, canvas.height);
      if (tile) {
        const w = canvas.width / dpr;
        const h = canvas.height / dpr;
        for (let y = 0; y < h; y += fh) for (let x = 0; x < w; x += fw) ctx.drawImage(img, f[0], f[1], sheet.w, sheet.h, x, y, fw, fh);
      } else {
        ctx.drawImage(img, f[0], f[1], sheet.w, sheet.h, 0, 0, fw, fh);
      }
    };
    size();
    let ro: ResizeObserver | undefined;
    if (tile && canvas.parentElement && typeof ResizeObserver !== "undefined") {
      ro = new ResizeObserver(() => {
        size();
        draw(last);
      });
      ro.observe(canvas.parentElement);
    }
    let last = staticFrame(sheet);
    if (mode === "static" || budget === "minimal") {
      draw(last);
      if (mode === "once") {
        const t = window.setTimeout(() => doneRef.current?.(), 1200);
        return () => {
          window.clearTimeout(t);
          ro?.disconnect();
        };
      }
      return () => ro?.disconnect();
    }
    if (!visible && mode === "loop") {
      draw(last);
      return () => ro?.disconnect();
    }
    let start = -1;
    let finished = false;
    const unsub = subscribe((now) => {
      if (start < 0) start = now;
      const { index, done } = frameAt(sheet, now - start, mode === "loop");
      if (index !== last) {
        last = index;
        draw(index);
      }
      if (done && !finished) {
        finished = true;
        doneRef.current?.();
      }
    });
    draw(0);
    last = 0;
    return () => {
      unsub();
      ro?.disconnect();
    };
  }, [loaded, mode, scale, tile, budget, visible]);

  return (
    <canvas
      ref={ref}
      aria-hidden
      className={className}
      style={{ imageRendering: "pixelated", opacity, pointerEvents: "none", ...style }}
    />
  );
}

/** The loaded sheet for an asset (for layout math), or null until ready. */
export function useSheet(asset: string | undefined): Sheet | null {
  const [sheet, setSheet] = useState<Sheet | null>(null);
  useEffect(() => {
    let live = true;
    if (!asset) return;
    void loadSprite(asset).then((l) => {
      if (live) setSheet(l?.sheet ?? null);
    });
    return () => {
      live = false;
    };
  }, [asset]);
  return asset ? sheet : null;
}
