import assert from "node:assert/strict";
import { test } from "node:test";

import { lensErrorKey, sourceErrorKey } from "./lens-errors.ts";

test("source error codes map to translated keys, with GitHub/URL families and a fallback", () => {
  assert.equal(sourceErrorKey("too_large"), "lens.sourceErrors.too_large");
  assert.equal(sourceErrorKey("github_not_found"), "lens.sourceErrors.github");
  assert.equal(sourceErrorKey("url_gone"), "lens.sourceErrors.url");
  assert.equal(sourceErrorKey("something_new"), "lens.sourceErrors.other");
});

test("action errors fall back by status", () => {
  assert.equal(lensErrorKey("already_bound"), "lens.errors.already_bound");
  assert.equal(lensErrorKey("weird", 503), "lens.errors.unavailable");
  assert.equal(lensErrorKey(undefined, 400), "lens.actionFailed");
});
