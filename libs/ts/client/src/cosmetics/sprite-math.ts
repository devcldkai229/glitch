/**
 * Pure helpers for PVFX sprite sheets (GL-ADR-034). Leaf module, node --test.
 */

export type Sheet = {
  /** Canvas size of one frame in source pixels. */
  w: number;
  h: number;
  pivot: [number, number];
  loop: boolean;
  /** [x, y, duration_ms] per frame. */
  frames: [number, number, number][];
};

const KEY = /^pvfx\/([a-z]+)\/([a-z0-9-]+)(?:@([a-z]+))?$/;
const UPLOADED = /^asset\/([0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12})$/;

/**
 * Sprite-sheet folder for an asset key, or null for anything off the
 * whitelist: bundled PVFX sheets are static files; Designer Studio uploads
 * (asset/<uuid>, GL-ADR-035) stream through the BFF from Cosmetics.
 */
export function assetBase(key: string): string | null {
  const up = UPLOADED.exec(key);
  if (up) return `/api/cosmetics/assets/${up[1]}`;
  const m = KEY.exec(key);
  if (!m) return null;
  const [, family, effect, variant] = m;
  return `/cosmetics/pvfx/${family}/${variant ? `${effect}--${variant}` : effect}`;
}

export function totalMs(sheet: Sheet): number {
  let t = 0;
  for (const f of sheet.frames) t += Math.max(1, f[2]);
  return t;
}

/**
 * Frame index at `elapsed` ms. Loops wrap; one-shots hold the last frame and
 * report done once the clip has played.
 */
export function frameAt(sheet: Sheet, elapsed: number, loop: boolean): { index: number; done: boolean } {
  const n = sheet.frames.length;
  if (n === 0) return { index: 0, done: true };
  const total = totalMs(sheet);
  let t = Math.max(0, elapsed);
  if (loop) t %= total;
  else if (t >= total) return { index: n - 1, done: true };
  for (let i = 0; i < n; i++) {
    const d = Math.max(1, sheet.frames[i][2]);
    if (t < d) return { index: i, done: false };
    t -= d;
  }
  return { index: n - 1, done: !loop };
}

/** The frame shown when motion is off: first frame of a loop, the peak (middle) of a one-shot. */
export function staticFrame(sheet: Sheet): number {
  return sheet.loop ? 0 : Math.floor(sheet.frames.length / 2);
}

/**
 * Integer pixel scale so the sprite's larger side is about `targetPx` CSS
 * pixels; pixel art stays crisp (no uneven nearest-neighbour pixels). Below
 * one source pixel per CSS pixel it scales down smoothly.
 */
export function pixelScale(sheet: Pick<Sheet, "w" | "h">, targetPx: number): number {
  const raw = targetPx / Math.max(sheet.w, sheet.h, 1);
  if (raw >= 1) return Math.max(1, Math.round(raw));
  return Math.max(0.25, raw);
}

/**
 * Entrance reveal timing (ms): when the effect starts and when the avatar /
 * name arrive. "effect_first" lets most of the effect play before the person
 * appears; "avatar_first" lands the person, then the effect.
 */
export const MAX_REVEAL_MS = 2000;

export function revealDelays(reveal: string | undefined, effectMs: number, gapMs?: number): { effect: number; avatar: number } {
  const set = gapMs && gapMs > 0 ? Math.min(MAX_REVEAL_MS, Math.round(gapMs)) : 0;
  const lead = set || Math.min(1500, Math.max(500, Math.round(effectMs * 0.6)));
  if (reveal === "effect_first") return { effect: 0, avatar: lead };
  if (reveal === "avatar_first") return { effect: set || 700, avatar: 0 };
  return { effect: 0, avatar: 0 };
}

export type Anchor = "center" | "top" | "bottom" | "left" | "right";

/**
 * Where a sprite sits in its host box, as CSS percentages of the box: the
 * anchor's reference point moved by the offset (fractions of the box, each
 * clamped to -1.5..1.5). Used with translate(-50%, -50%) on the sprite.
 */
export function placement(anchor: Anchor | undefined, offset: [number, number] | undefined): { left: number; top: number } {
  const base: Record<Anchor, [number, number]> = { center: [50, 50], top: [50, 0], bottom: [50, 100], left: [0, 50], right: [100, 50] };
  const [bx, by] = base[anchor ?? "center"] ?? base.center;
  // Offsets reach ±150% of the box so an effect can sit well outside it (GL-ADR-037).
  const clamp = (v: number) => Math.max(-1.5, Math.min(1.5, Number.isFinite(v) ? v : 0));
  const [dx, dy] = offset ?? [0, 0];
  return { left: bx + clamp(dx) * 100, top: by + clamp(dy) * 100 };
}

/** CSS translate that keeps a sprite inside its box at the anchor edge. */
export function anchorTranslate(anchor: Anchor | undefined): string {
  switch (anchor) {
    case "top":
      return "translate(-50%, 0)";
    case "bottom":
      return "translate(-50%, -100%)";
    case "left":
      return "translate(0, -50%)";
    case "right":
      return "translate(-100%, -50%)";
    default:
      return "translate(-50%, -50%)";
  }
}

/**
 * CSS translate that puts the sheet's pivot (its impact / ground point) on
 * the placement point: a lightning bolt strikes the avatar, a sprout grows
 * from it. Entrance surfaces use this instead of centring the frame.
 */
/** CSS appended to a sprite's transform for a designer rotation ("" when none). */
export function rotateCss(deg: number | undefined): string {
  return deg ? ` rotate(${deg}deg)` : "";
}

export function pivotTranslate(sheet: Pick<Sheet, "pivot" | "w" | "h">, scale: number): string {
  const [px, py] = sheet.pivot ?? [sheet.w / 2, sheet.h / 2];
  return `translate(${-(px * scale)}px, ${-(py * scale)}px)`;
}
