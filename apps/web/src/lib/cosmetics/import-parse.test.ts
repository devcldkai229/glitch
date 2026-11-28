import assert from "node:assert/strict";
import test from "node:test";

import { cleanName, gridFor, nameFromDir, needsRepack, planImport, sheetFromAseprite, sheetFromGlitch, sheetFromPair, sheetFromPvfx, sheetFromStrip } from "./import-parse.ts";

test("PVFX folders: lit/grid by default, recipe.json never read", () => {
  const root = "pvfx/effects/fire/campfire";
  const { jobs, skipped } = planImport([
    `${root}/lit/grid/manifest.json`,
    `${root}/lit/grid/recipe.json`,
    `${root}/lit/grid/sprite-sheet.png`,
    `${root}/lit/packed/manifest.json`,
    `${root}/lit/packed/sprite-sheet.png`,
    `${root}/strict/grid/manifest.json`,
    `${root}/strict/grid/sprite-sheet.png`,
  ]);
  assert.equal(jobs.length, 1);
  assert.deepEqual(jobs[0], { dir: `${root}/lit/grid`, kind: "pvfx", name: "Campfire", family: "fire", pngs: [`${root}/lit/grid/sprite-sheet.png`], json: `${root}/lit/grid/manifest.json` });
  assert.equal(skipped.length, 2);
  const all = planImport([`${root}/strict/grid/manifest.json`, `${root}/strict/grid/sprite-sheet.png`], { preferLitGrid: false });
  assert.equal(all.jobs[0]?.name, "Campfire · strict/grid");
});

test("variants, GLITCH sheets, Aseprite, sequences and singles", () => {
  assert.deepEqual(nameFromDir("effects/ambient/crystal-glow/variants/ember/lit/grid"), { name: "Crystal Glow (Ember)", family: "ambient" });
  // Picked the family folder itself: no "effects" segment in the relative path.
  assert.deepEqual(nameFromDir("holy/halo-crown/lit/grid"), { name: "Halo Crown", family: "holy" });
  assert.deepEqual(nameFromDir("halo-crown/lit/grid"), { name: "Halo Crown", family: "pvfx" });
  const { jobs } = planImport([
    "mine/halo/sheet.json",
    "mine/halo/sheet.png",
    "ase/spark.json",
    "ase/spark.png",
    "seq/flame/frame_10.png",
    "seq/flame/frame_2.png",
    "seq/flame/frame_1.png",
    "stills/star.png",
  ]);
  const kinds = Object.fromEntries(jobs.map((j) => [j.kind, j]));
  assert.equal(kinds.glitch?.name, "Halo");
  assert.equal(kinds.pair?.name, "Spark");
  assert.deepEqual(kinds.sequence?.pngs, ["seq/flame/frame_1.png", "seq/flame/frame_2.png", "seq/flame/frame_10.png"]);
  assert.equal(kinds.single?.name, "Star");
});

test("manifest conversions", () => {
  const pvfx = sheetFromPvfx({
    loop_mode: "loop",
    source_size: [12, 20],
    pivot: [6, 18],
    frames: [
      { duration: { numerator_ms: 75, denominator: 1 }, sheet: { x: 0, y: 0, width: 12, height: 20 } },
      { duration: { numerator_ms: 1, denominator: 1 }, sheet: { x: 12, y: 0, width: 12, height: 20 } },
    ],
  });
  assert.deepEqual(pvfx, { w: 12, h: 20, pivot: [6, 18], loop: true, frames: [[0, 0, 75], [12, 0, 16]] });
  // Trimmed (packed) frames are not uniform: refused.
  assert.equal(sheetFromPvfx({ source_size: [12, 20], frames: [{ sheet: { x: 0, y: 0, width: 5, height: 5 } }] }), null);
  assert.equal(sheetFromGlitch({ w: 8, h: 8, frames: [[0, 0, "x"]] }), null);
  assert.deepEqual(sheetFromAseprite({ frames: { a: { frame: { x: 0, y: 0, w: 4, h: 4 }, duration: 90 } } })?.frames, [[0, 0, 90]]);
  assert.equal(sheetFromAseprite({ frames: [{ frame: { x: 0, y: 0, w: 4, h: 4 } }, { frame: { x: 4, y: 0, w: 5, h: 4 } }] }), null);
  const g = gridFor(10, 32, 32);
  assert.equal(g?.cols, 4);
  assert.equal(g?.rows, 3);
  assert.deepEqual(g?.sheet.frames[5], [32, 32, 100]);
  assert.equal(gridFor(2000, 1024, 1024), null);
});

test("Fantasy Spell Effects layout: many pairs per folder, gifs and previews ignored", () => {
  const { jobs } = planImport([
    "fx/README.txt",
    "fx/index.json",
    "fx/preview_sheet.png",
    "fx/effects/arcane/fx_carddraw.gif",
    "fx/effects/arcane/fx_carddraw.json",
    "fx/effects/arcane/fx_carddraw.png",
    "fx/effects/arcane/fx_f2_ancestralpact.json",
    "fx/effects/arcane/fx_f2_ancestralpact.png",
    "fx/effects/fire/f3_fx_blaze.json",
    "fx/effects/fire/f3_fx_blaze.png",
  ]);
  assert.deepEqual(
    jobs.map((j) => [j.kind, j.family, j.name]),
    [
      ["pair", "arcane", "Carddraw"],
      ["pair", "arcane", "Ancestralpact"],
      ["pair", "fire", "Blaze"],
    ],
  );
  assert.equal(cleanName("fx_f2_bbs_arcaneheart"), "Arcaneheart");
});

test("strip manifests and repacking", () => {
  const m = { frames: 28, frame_width: 200, frame_height: 200, fps: 12.5, frame_duration_ms: 80 };
  const strip = sheetFromStrip(m, 5600, 200);
  assert.equal(strip?.frames.length, 28);
  assert.deepEqual(strip?.frames[27], [5400, 0, 80]);
  assert.deepEqual(strip?.pivot, [100, 100]);
  assert.equal(strip?.loop, false);
  assert.equal(needsRepack(5600, 200), true);
  assert.equal(needsRepack(4000, 200), false);
  // Image too small for the declared frames: refused.
  assert.equal(sheetFromStrip(m, 1000, 200), null);
  // sheetFromPair prefers explicit formats, then strips.
  assert.equal(sheetFromPair({ w: 8, h: 8, frames: [[0, 0, 80]] }, 8, 8)?.w, 8);
  assert.equal(sheetFromPair(m, 5600, 200)?.frames.length, 28);
});
