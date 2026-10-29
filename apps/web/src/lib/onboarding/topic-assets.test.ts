/**
 * Ensures every onboarding topic image exists on disk.
 * Run via: node --test --experimental-strip-types src/lib/onboarding/topic-assets.test.ts
 */
import assert from "node:assert/strict";
import { existsSync, readFileSync, readdirSync } from "node:fs";
import path from "node:path";
import { describe, it } from "node:test";
import { fileURLToPath } from "node:url";

const here = path.dirname(fileURLToPath(import.meta.url));
const publicTopics = path.resolve(here, "../../../public/topics");
const topicsSource = path.resolve(here, "../../data/onboarding/topics.ts");

function parseRegistry(): { key: string; imageSrc: string }[] {
  const src = readFileSync(topicsSource, "utf8");
  const entries: { key: string; imageSrc: string }[] = [];
  const re = /key:\s*"([^"]+)"[\s\S]*?imageSrc:\s*"([^"]+)"/g;
  let m: RegExpExecArray | null;
  while ((m = re.exec(src)) !== null) {
    entries.push({ key: m[1]!, imageSrc: m[2]! });
  }
  return entries;
}

describe("onboarding topic assets", () => {
  const topics = parseRegistry();

  it("parses topic registry entries", () => {
    assert.ok(topics.length >= 40, `expected many topics, got ${topics.length}`);
  });

  it("registers local webp paths under /topics/", () => {
    for (const topic of topics) {
      assert.ok(
        topic.imageSrc.startsWith("/topics/"),
        `${topic.key} imageSrc should be under /topics/`,
      );
      assert.match(
        topic.imageSrc,
        /\.webp$/,
        `${topic.key} should use a .webp asset`,
      );
    }
  });

  it("every imageSrc file exists under public/", () => {
    const missing: string[] = [];
    for (const topic of topics) {
      const file = path.basename(topic.imageSrc);
      const abs = path.join(publicTopics, file);
      if (!existsSync(abs)) {
        missing.push(`${topic.key} → ${topic.imageSrc}`);
      }
    }
    assert.deepEqual(
      missing,
      [],
      `Missing topic images:\n${missing.join("\n")}`,
    );
  });

  it("does not reuse the same asset path for different topics", () => {
    const seen = new Map<string, string>();
    for (const topic of topics) {
      const prev = seen.get(topic.imageSrc);
      assert.equal(
        prev,
        undefined,
        `Duplicate image ${topic.imageSrc}: ${prev} and ${topic.key}`,
      );
      seen.set(topic.imageSrc, topic.key);
    }
  });

  it("public topic folder has matching webp files for registry", () => {
    const onDisk = new Set(
      readdirSync(publicTopics).filter((f) => f.endsWith(".webp")),
    );
    for (const topic of topics) {
      const file = path.basename(topic.imageSrc);
      assert.ok(onDisk.has(file), `disk missing ${file} for ${topic.key}`);
    }
  });
});
