/**
 * Run: node --test --experimental-strip-types src/lib/community/slug.test.ts
 */
import assert from "node:assert/strict";
import { describe, it } from "node:test";

import {
  isValidCommunitySlug,
  normalizeCommunitySlug,
  slugFromName,
} from "./slug.ts";

describe("community slug", () => {
  it("normalizes names", () => {
    assert.equal(slugFromName("Signal Lab"), "signal-lab");
    assert.equal(normalizeCommunitySlug("  Hello__World!! "), "hello-world");
  });

  it("validates length and charset", () => {
    assert.equal(isValidCommunitySlug("ab"), true);
    assert.equal(isValidCommunitySlug("a"), false);
    assert.equal(isValidCommunitySlug("Bad_Slug"), false);
    assert.equal(isValidCommunitySlug("ok-slug-2"), true);
  });
});
