/**
 * Ensures every Home activity / community image path exists on disk.
 * Run via: node --test --experimental-strip-types src/lib/home/home-assets.test.ts
 */
import assert from "node:assert/strict";
import { existsSync, readdirSync, readFileSync } from "node:fs";
import path from "node:path";
import { describe, it } from "node:test";
import { fileURLToPath } from "node:url";

const here = path.dirname(fileURLToPath(import.meta.url));
const publicTopics = path.resolve(here, "../../../public/topics");
const dataDir = path.resolve(here, "../../data/home");

function collectTopicPaths(file: string): string[] {
  const src = readFileSync(path.join(dataDir, file), "utf8");
  const paths: string[] = [];
  const re = /["'](\/topics\/[^"']+\.webp)["']/g;
  let m: RegExpExecArray | null;
  while ((m = re.exec(src)) !== null) {
    paths.push(m[1]!);
  }
  return paths;
}

describe("home topic assets", () => {
  const files = [
    "activity-fixtures.ts",
    "home-fixtures.ts",
  ];
  const allPaths = [...new Set(files.flatMap(collectTopicPaths))];

  it("finds local /topics/*.webp references in home fixtures", () => {
    assert.ok(allPaths.length >= 8, `expected paths, got ${allPaths.length}`);
  });

  it("every referenced webp exists under public/topics", () => {
    const missing: string[] = [];
    for (const p of allPaths) {
      const abs = path.join(publicTopics, path.basename(p));
      if (!existsSync(abs)) missing.push(p);
    }
    assert.deepEqual(missing, [], `Missing:\n${missing.join("\n")}`);
  });

  it("public/topics contains webp files", () => {
    const onDisk = readdirSync(publicTopics).filter((f) => f.endsWith(".webp"));
    assert.ok(onDisk.length >= 40);
  });
});
