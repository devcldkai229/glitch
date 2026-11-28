/**
 * Designer Studio folder import (GL-ADR-035): turns a picked folder (file
 * paths + JSON text) into upload jobs with a compact frame manifest. Pure
 * helpers, leaf module (node --test). The browser part (reading files,
 * packing PNG sequences on a canvas) lives in the import panel.
 *
 * Recognised layouts, per directory:
 * - PVFX Foundry: manifest.json + sprite-sheet.png (recipe.json is never read)
 * - GLITCH: sheet.json + sheet.png (the format the renderer reads)
 * - Pairs <name>.json + <name>.png, many per folder: Aseprite "Export Sprite
 *   Sheet" (frames + meta.image) or a strip/grid manifest (frames,
 *   frame_width, frame_height, frame_duration_ms | fps), e.g. Fantasy Spell
 *   Effects; the JSON decides at build time (sheetFromPair)
 * - A PNG sequence (frame_000.png, frame_001.png, …): packed into a grid
 * - A single PNG: one still frame
 */

import type { Sheet } from "./sprite-math.ts";

export type License = "CC0" | "CC-BY" | "OWN" | "LICENSED";

export type ImportMeta = {
  name: string;
  family: string;
  source_path: string;
  license: License;
  attribution: string;
  sheet: Sheet;
};

export type JobKind = "pvfx" | "glitch" | "pair" | "sequence" | "single";

export type Job = {
  /** Directory of the job inside the picked folder ("" for the root). */
  dir: string;
  kind: JobKind;
  name: string;
  family: string;
  /** PNG paths: one sheet, or the ordered frames of a sequence. */
  pngs: string[];
  /** Manifest path for pvfx / glitch / aseprite. */
  json?: string;
};

export type PlanOptions = {
  /** PVFX: import only the lit tier, grid layout (uniform frames). Default true. */
  preferLitGrid?: boolean;
};

const MAX_SEQUENCE = 256;

function dirOf(path: string): string {
  const i = path.lastIndexOf("/");
  return i < 0 ? "" : path.slice(0, i);
}

function baseOf(path: string): string {
  return path.slice(path.lastIndexOf("/") + 1);
}

export function slugify(s: string): string {
  return (
    s
      .normalize("NFKD")
      .replace(/[̀-ͯ]/g, "")
      .toLowerCase()
      .replace(/[^a-z0-9]+/g, "-")
      .replace(/^-+|-+$/g, "")
      .slice(0, 40) || "misc"
  );
}

export function titleCase(slug: string): string {
  return slug
    .split(/[-_\s]+/)
    .filter(Boolean)
    .map((w) => w[0]!.toUpperCase() + w.slice(1))
    .join(" ");
}

/**
 * Name and family from a directory path. PVFX exports end in
 * <effect>[/variants/<variant>]/<tier>/<layout> under a family folder, whatever
 * folder the designer picked (effects/, effects/<family>/ or one effect).
 */
export function nameFromDir(dir: string, fallbackFamily = "imported"): { name: string; family: string } {
  const parts = dir.split("/").filter(Boolean);
  const n = parts.length;
  const tier = parts[n - 2];
  const layout = parts[n - 1];
  if (n >= 3 && (tier === "lit" || tier === "strict") && (layout === "grid" || layout === "packed")) {
    const variant = parts[n - 4] === "variants" ? parts[n - 3] : undefined;
    const effect = variant ? parts[n - 5] : parts[n - 3];
    const family = variant ? parts[n - 6] : parts[n - 4];
    let name = titleCase(effect ?? "Effect");
    if (variant) name += ` (${titleCase(variant)})`;
    if (!(tier === "lit" && layout === "grid")) name += ` · ${tier}/${layout}`;
    return { name: name.slice(0, 80), family: slugify(family && family !== "effects" ? family : "pvfx") };
  }
  const last = parts[n - 1];
  const parent = parts[n - 2];
  return { name: titleCase(last ?? "Untitled").slice(0, 80) || "Untitled", family: slugify(parent ?? fallbackFamily) };
}

/** Pack-level previews and contact sheets are not effects. */
function isPreview(path: string): boolean {
  return /(^|[_\-\s])(preview|thumbnail|thumb|contact|cover|banner)([_\-\s.]|$)/i.test(baseOf(path).replace(/\.png$/i, ""));
}

function single(dir: string, p: string): Job {
  return { dir, kind: "single", name: cleanName(baseOf(p).replace(/\.png$/i, "")), family: slugify(baseOf(dir) || "imported"), pngs: [p] };
}

/** "fx_f2_ancestralpact" → "Ancestralpact": drops pack prefixes (fx, f2, bbs). */
export function cleanName(base: string): string {
  const words = base.split(/[-_\s]+/).filter((w) => w && !/^(fx|vfx|sfx|f\d+|bbs|spr|anim)$/i.test(w));
  return (titleCase(words.join("-")) || titleCase(base) || "Untitled").slice(0, 80);
}

function frameNumber(path: string): number {
  const m = /(\d+)(?=\.png$)/i.exec(baseOf(path));
  return m ? Number(m[1]) : Number.NaN;
}

/** Group picked files into import jobs. Paths use "/" and are relative to the picked folder. */
export function planImport(paths: string[], opts: PlanOptions = {}): { jobs: Job[]; skipped: string[] } {
  const preferLitGrid = opts.preferLitGrid ?? true;
  const byDir = new Map<string, string[]>();
  for (const p of paths) {
    const d = dirOf(p);
    const list = byDir.get(d) ?? [];
    list.push(p);
    byDir.set(d, list);
  }
  const jobs: Job[] = [];
  const skipped: string[] = [];
  for (const [dir, files] of [...byDir.entries()].sort(([a], [b]) => a.localeCompare(b))) {
    const has = (name: string) => files.find((f) => baseOf(f).toLowerCase() === name);
    const pngs = files.filter((f) => /\.png$/i.test(f));
    const jsons = files.filter((f) => /\.json$/i.test(f) && baseOf(f).toLowerCase() !== "recipe.json");
    const { name, family } = nameFromDir(dir);
    const pvfxManifest = has("manifest.json");
    const pvfxSheet = has("sprite-sheet.png");
    if (pvfxManifest && pvfxSheet) {
      const parts = dir.split("/");
      const layout = parts[parts.length - 1];
      const tier = parts[parts.length - 2];
      if (preferLitGrid && !(tier === "lit" && layout === "grid")) {
        skipped.push(dir);
        continue;
      }
      jobs.push({ dir, kind: "pvfx", name, family, pngs: [pvfxSheet], json: pvfxManifest });
      continue;
    }
    const gSheet = has("sheet.json");
    const gPng = has("sheet.png");
    if (gSheet && gPng) {
      jobs.push({ dir, kind: "glitch", name, family, pngs: [gPng], json: gSheet });
      continue;
    }
    // <name>.json + <name>.png pairs (Aseprite exports, strip manifests): many per folder.
    const paired = new Set<string>();
    for (const j of jsons) {
      const png = pngs.find((p) => p.replace(/\.png$/i, "") === j.replace(/\.json$/i, ""));
      if (!png) continue;
      paired.add(png);
      jobs.push({ dir, kind: "pair", name: cleanName(baseOf(png).replace(/\.png$/i, "")), family: slugify(baseOf(dir) || "imported"), pngs: [png], json: j });
    }
    if (paired.size > 0) {
      for (const p of pngs) if (!paired.has(p) && !isPreview(p)) jobs.push(single(dir, p));
      continue;
    }
    if (pngs.length >= 2 && pngs.every((p) => Number.isFinite(frameNumber(p)))) {
      if (pngs.length > MAX_SEQUENCE) {
        skipped.push(dir);
        continue;
      }
      const ordered = [...pngs].sort((a, b) => frameNumber(a) - frameNumber(b));
      jobs.push({ dir, kind: "sequence", name, family, pngs: ordered });
      continue;
    }
    for (const p of pngs) if (!isPreview(p)) jobs.push(single(dir, p));
    if (pngs.length === 0 && files.some((f) => !/\.(json|txt|md)$/i.test(f))) skipped.push(dir);
  }
  return { jobs, skipped };
}

type PvfxManifest = {
  loop_mode?: string;
  source_size?: [number, number];
  pivot?: [number, number];
  frames?: { duration?: { numerator_ms?: number; denominator?: number }; sheet?: { x: number; y: number; width: number; height: number } }[];
};

const clampMs = (ms: number) => Math.min(5000, Math.max(16, Math.round(ms)));

/** PVFX export manifest → Sheet (uniform frames only; trimmed "packed" layouts return null). */
export function sheetFromPvfx(m: PvfxManifest): Sheet | null {
  const [w, h] = m.source_size ?? [0, 0];
  if (!w || !h || !m.frames?.length) return null;
  const frames: [number, number, number][] = [];
  for (const f of m.frames) {
    if (!f.sheet || f.sheet.width !== w || f.sheet.height !== h) return null;
    const ms = (f.duration?.numerator_ms ?? 100) / (f.duration?.denominator || 1);
    frames.push([f.sheet.x, f.sheet.y, clampMs(ms)]);
  }
  return { w, h, pivot: m.pivot ?? [Math.floor(w / 2), h], loop: m.loop_mode === "loop", frames };
}

/** GLITCH sheet.json → Sheet (validated shape). */
export function sheetFromGlitch(j: unknown): Sheet | null {
  const s = j as Partial<Sheet>;
  if (!s || typeof s.w !== "number" || typeof s.h !== "number" || !Array.isArray(s.frames) || s.frames.length === 0) return null;
  const frames = s.frames.filter((f) => Array.isArray(f) && f.length === 3 && f.every((n) => typeof n === "number"));
  if (frames.length !== s.frames.length) return null;
  return {
    w: s.w,
    h: s.h,
    pivot: Array.isArray(s.pivot) ? (s.pivot as [number, number]) : [Math.floor(s.w / 2), s.h],
    loop: s.loop !== false,
    frames: frames.map(([x, y, ms]) => [x, y, clampMs(ms)]),
  };
}

type AseFrame = { frame: { x: number; y: number; w: number; h: number }; duration?: number };

/** Aseprite JSON (array or hash export) → Sheet; frames must share one size. */
export function sheetFromAseprite(j: unknown): Sheet | null {
  const raw = (j as { frames?: AseFrame[] | Record<string, AseFrame> })?.frames;
  const list: AseFrame[] = Array.isArray(raw) ? raw : raw && typeof raw === "object" ? Object.values(raw) : [];
  if (list.length === 0 || !list[0]?.frame) return null;
  const { w, h } = list[0].frame;
  const frames: [number, number, number][] = [];
  for (const f of list) {
    if (!f.frame || f.frame.w !== w || f.frame.h !== h) return null;
    frames.push([f.frame.x, f.frame.y, clampMs(f.duration ?? 100)]);
  }
  return { w, h, pivot: [Math.floor(w / 2), h], loop: true, frames };
}

/** Grid layout for packing n frames of w×h into one sheet (≤ 4096 px a side). */
export function gridFor(n: number, w: number, h: number, ms = 100): { cols: number; rows: number; sheet: Sheet } | null {
  if (n < 1 || w < 1 || h < 1) return null;
  const cols = Math.max(1, Math.min(n, Math.floor(4096 / w), Math.ceil(Math.sqrt(n))));
  const rows = Math.ceil(n / cols);
  if (rows * h > 4096) return null;
  const frames: [number, number, number][] = [];
  for (let i = 0; i < n; i++) frames.push([(i % cols) * w, Math.floor(i / cols) * h, clampMs(ms)]);
  return { cols, rows, sheet: { w, h, pivot: [Math.floor(w / 2), h], loop: true, frames } };
}

type StripManifest = { frames?: number; frame_width?: number; frame_height?: number; frame_duration_ms?: number; fps?: number; loop?: boolean };

/**
 * Strip/grid manifest (equal cells, row-major, effect centred in each cell)
 * → Sheet, given the image size. Spell effects are one-shots unless the
 * manifest says loop.
 */
export function sheetFromStrip(j: unknown, imgW: number, imgH: number): Sheet | null {
  const m = j as StripManifest;
  const n = m?.frames;
  const w = m?.frame_width;
  const h = m?.frame_height;
  if (!Number.isInteger(n) || !Number.isInteger(w) || !Number.isInteger(h) || n! < 1 || w! < 1 || h! < 1) return null;
  const cols = Math.floor(imgW / w!);
  if (cols < 1 || Math.ceil(n! / cols) * h! > imgH) return null;
  const ms = m.frame_duration_ms ?? (m.fps ? 1000 / m.fps : 100);
  const frames: [number, number, number][] = [];
  for (let i = 0; i < n!; i++) frames.push([(i % cols) * w!, Math.floor(i / cols) * h!, clampMs(ms)]);
  return { w: w!, h: h!, pivot: [Math.floor(w! / 2), Math.floor(h! / 2)], loop: m.loop === true, frames };
}

/** A <name>.json + <name>.png pair: GLITCH sheet, Aseprite export or strip manifest. */
export function sheetFromPair(j: unknown, imgW: number, imgH: number): Sheet | null {
  return sheetFromGlitch(j) ?? sheetFromAseprite(j) ?? sheetFromStrip(j, imgW, imgH);
}

/** Server limit: a sheet image is at most 4096 px a side; wider strips are re-packed into a grid. */
export const MAX_SHEET_SIDE = 4096;

export function needsRepack(imgW: number, imgH: number): boolean {
  return imgW > MAX_SHEET_SIDE || imgH > MAX_SHEET_SIDE;
}
