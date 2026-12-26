import assert from "node:assert/strict";
import { describe, it } from "node:test";

import { safeReturnPath } from "./return-path.ts";

describe("safeReturnPath", () => {
  it("keeps same-origin relative paths", () => {
    assert.equal(safeReturnPath("/app/c/1?tab=settings"), "/app/c/1?tab=settings");
  });
  it("refuses absolute, protocol-relative and backslash URLs", () => {
    for (const bad of ["https://evil.test/", "//evil.test/x", "/\\evil.test", "javascript:alert(1)", "app", "", null, "/a\u0000b"]) {
      assert.equal(safeReturnPath(bad), null, String(bad));
    }
  });
});
