/**
 * Run: node --test --experimental-strip-types src/lib/community/lifecycle.test.ts
 */
import assert from "node:assert/strict";
import { describe, it } from "node:test";

import {
  canArchive,
  canDelete,
  canRestore,
  isReadOnlyLifecycle,
} from "./lifecycle.ts";

describe("lifecycle transitions", () => {
  it("archive only from ACTIVE by owner", () => {
    assert.equal(canArchive("ACTIVE", true).ok, true);
    assert.equal(canArchive("ACTIVE", false).ok, false);
    assert.equal(canArchive("ARCHIVED", true).ok, false);
    assert.equal(canArchive("DELETING", true).ok, false);
  });

  it("restore only from ARCHIVED by owner", () => {
    assert.equal(canRestore("ARCHIVED", true).ok, true);
    assert.equal(canRestore("ACTIVE", true).ok, false);
    assert.equal(canRestore("ARCHIVED", false).ok, false);
  });

  it("delete requires exact name confirm", () => {
    const bad = canDelete("ACTIVE", true, "Wrong", "Signal Lab");
    assert.equal(bad.ok, false);
    if (!bad.ok) assert.equal(bad.reason, "confirm_mismatch");

    const notOwner = canDelete("ACTIVE", false, "Signal Lab", "Signal Lab");
    assert.equal(notOwner.ok, false);

    const ok = canDelete("ARCHIVED", true, "Signal Lab", "Signal Lab");
    assert.equal(ok.ok, true);
    if (ok.ok) assert.equal(ok.next, "DELETING");

    assert.equal(canDelete("DELETING", true, "Signal Lab", "Signal Lab").ok, false);
  });

  it("read-only when archived or deleting", () => {
    assert.equal(isReadOnlyLifecycle("ACTIVE"), false);
    assert.equal(isReadOnlyLifecycle("ARCHIVED"), true);
    assert.equal(isReadOnlyLifecycle("DELETING"), true);
  });
});
