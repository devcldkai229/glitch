#!/usr/bin/env node
/**
 * Imports the PVFX Foundry sprite sheets the cosmetics catalog uses
 * (GL-ADR-034) into apps/web/public/cosmetics/pvfx/.
 *
 * - Reads services/cosmetics/internal/catalog/catalog.json for asset keys
 *   (`pvfx/<family>/<effect>` or `pvfx/<family>/<effect>@<variant>`).
 * - Verifies every source file against the pack's CHECKSUMS.sha256 and
 *   refuses paths outside the pack (no zip-slip, no arbitrary files).
 * - Copies only CC0-scoped files (effects/** sprite-sheet.png + manifest
 *   facts), writing a compact sheet.json: canvas size, pivot, loop and per
 *   frame [x, y, duration_ms]. recipe.json and tooling are never copied.
 *
 *   node tools/cosmetics-import.mjs [path/to/pvfx-pack]
 */
import { createHash } from "node:crypto";
import { copyFileSync, existsSync, mkdirSync, readFileSync, writeFileSync } from "node:fs";
import { dirname, join, relative, resolve, sep } from "node:path";
import { fileURLToPath } from "node:url";

const repo = resolve(dirname(fileURLToPath(import.meta.url)), "..");
const pack = resolve(process.argv[2] ?? join(repo, "tools", "pvfx-foundry-thirteen-spritesheets"));
const out = join(repo, "apps", "web", "public", "cosmetics", "pvfx");
const catalog = JSON.parse(readFileSync(join(repo, "services", "cosmetics", "internal", "catalog", "catalog.json"), "utf8"));

if (!existsSync(join(pack, "CHECKSUMS.sha256"))) {
  console.error(`PVFX pack not found at ${pack}`);
  process.exit(1);
}
const sums = new Map();
for (const line of readFileSync(join(pack, "CHECKSUMS.sha256"), "utf8").split(/\r?\n/)) {
  const m = line.match(/^([0-9a-f]{64})\s+\*?(.+)$/);
  if (m) sums.set(m[2].trim(), m[1]);
}

const KEY = /^pvfx\/([a-z]+)\/([a-z0-9-]+)(?:@([a-z]+))?$/;
const keys = new Set();
for (const c of catalog.collections) for (const it of c.items) keys.add(it.render.asset);
// Live gift effects (GL-ADR-042) draw from the same verified pack.
for (const g of catalog.gift_effects ?? []) keys.add(g.render.asset);

function verified(rel) {
  const abs = resolve(pack, rel);
  if (!abs.startsWith(pack + sep)) throw new Error(`path escapes pack: ${rel}`);
  const want = sums.get(rel.split(sep).join("/"));
  if (!want) throw new Error(`not in CHECKSUMS.sha256: ${rel}`);
  const got = createHash("sha256").update(readFileSync(abs)).digest("hex");
  if (got !== want) throw new Error(`checksum mismatch: ${rel}`);
  return abs;
}

let count = 0;
for (const key of [...keys].sort()) {
  const m = key.match(KEY);
  if (!m) throw new Error(`bad asset key ${key}`);
  const [, family, effect, variant] = m;
  const base = variant ? `effects/${family}/${effect}/variants/${variant}/lit/grid` : `effects/${family}/${effect}/lit/grid`;
  const png = verified(`${base}/sprite-sheet.png`);
  const manifest = JSON.parse(readFileSync(verified(`${base}/manifest.json`), "utf8"));
  if (manifest.schema !== "pvfx.fx.export-manifest/1") throw new Error(`unknown manifest schema in ${base}`);
  const frames = manifest.frames.map((f) => [f.sheet.x, f.sheet.y, Math.round(f.duration.numerator_ms / (f.duration.denominator || 1))]);
  const sheet = {
    w: manifest.source_size[0],
    h: manifest.source_size[1],
    pivot: manifest.pivot,
    loop: manifest.loop_mode === "loop",
    frames,
  };
  const dir = join(out, family, variant ? `${effect}--${variant}` : effect);
  mkdirSync(dir, { recursive: true });
  copyFileSync(png, join(dir, "sheet.png"));
  writeFileSync(join(dir, "sheet.json"), JSON.stringify(sheet) + "\n");
  count++;
}

copyFileSync(verified("LICENSE.txt"), join(out, "LICENSE.txt"));
const version = readFileSync(join(pack, "VERSION"), "utf8").trim();
writeFileSync(
  join(out, "NOTICE.md"),
  `# PVFX Foundry sprite sheets\n\nSource: PVFX Foundry ${version} (pack id \`pvfx.foundry\`), \`lit/grid\` sprite sheets.\n` +
    `License: CC0 1.0 for \`effects/**/sprite-sheet.png\` and manifests (see LICENSE.txt). Credit is optional; kept for provenance.\n` +
    `Imported by \`tools/cosmetics-import.mjs\` after SHA-256 verification against the pack's CHECKSUMS.sha256.\n` +
    `Recipes, tooling and product marks are not included.\n`,
);
console.log(`imported ${count} sprite sheets from ${relative(repo, pack)} into ${relative(repo, out)}`);
