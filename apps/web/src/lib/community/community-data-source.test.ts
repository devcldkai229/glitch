/**
 * Run: node --test --experimental-strip-types src/lib/community/community-data-source.test.ts
 */
import assert from "node:assert/strict";
import { describe, it } from "node:test";

function resolveSource(
  nextPublic?: string,
  serverOnly?: string,
): "fixture" | "live" {
  const raw = (nextPublic ?? serverOnly ?? "fixture").trim().toLowerCase();
  return raw === "live" ? "live" : "fixture";
}

describe("community data source flag", () => {
  it("defaults to fixture", () => {
    assert.equal(resolveSource(undefined, undefined), "fixture");
    assert.equal(resolveSource("", ""), "fixture");
    assert.equal(resolveSource("FiXtUrE"), "fixture");
  });

  it("accepts live", () => {
    assert.equal(resolveSource("live"), "live");
    assert.equal(resolveSource(undefined, "live"), "live");
  });
});
