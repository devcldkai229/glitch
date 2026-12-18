/**
 * Where one sprite-sheet frame sits in sheet.png, and the sheet's full size,
 * so a static frame can be shown by clipping the image (no canvas on the
 * phone). Pure, so node --test runs it.
 */
import type { Sheet } from "@glitch/client/cosmetics/sprite-math";

/** Full sheet.png size implied by the frame list (frames never overlap its edge). */
export function sheetSize(sheet: Sheet): { width: number; height: number } {
  let width = sheet.w;
  let height = sheet.h;
  for (const [x, y] of sheet.frames) {
    width = Math.max(width, x + sheet.w);
    height = Math.max(height, y + sheet.h);
  }
  return { width, height };
}

/** Top-left of frame `index` (clamped), in source pixels. */
export function frameOrigin(sheet: Sheet, index: number): { x: number; y: number } {
  const f = sheet.frames[Math.max(0, Math.min(sheet.frames.length - 1, index))];
  return f ? { x: f[0], y: f[1] } : { x: 0, y: 0 };
}

/** Plain colour with alpha for a nameplate tint (`#rrggbb` -> rgba). */
export function tint(hex: string | undefined, alpha: number): string | null {
  const m = /^#([0-9a-f]{6})$/i.exec(hex ?? "");
  if (!m) return null;
  const n = parseInt(m[1]!, 16);
  return `rgba(${(n >> 16) & 255}, ${(n >> 8) & 255}, ${n & 255}, ${alpha})`;
}

/** Per-frame durations in ms (a missing or tiny duration plays at 60 fps). */
export function frameDurations(sheet: Sheet): number[] {
  return sheet.frames.map((f) => Math.max(16, f[2] || 100));
}

/**
 * Which frame shows `t` ms after the start. A loop wraps; a one-shot holds
 * the last frame and reports `done`. Runs on the UI thread (worklet).
 */
export function frameAt(durations: number[], t: number, loop: boolean): { index: number; done: boolean } {
  "worklet";
  const n = durations.length;
  if (n === 0) return { index: 0, done: true };
  let total = 0;
  for (let i = 0; i < n; i++) total += durations[i]!;
  let at = t < 0 ? 0 : t;
  if (loop) at = at % total;
  else if (at >= total) return { index: n - 1, done: true };
  for (let i = 0; i < n; i++) {
    at -= durations[i]!;
    if (at < 0) return { index: i, done: false };
  }
  return { index: n - 1, done: !loop };
}
