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
