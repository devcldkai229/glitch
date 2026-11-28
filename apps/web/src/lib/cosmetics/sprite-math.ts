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

/** Bundled sprite-sheet folder for an asset key, or null for anything off the whitelist. */
export function assetBase(key: string): string | null {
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
