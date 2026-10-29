/**
 * Hydrate failure policy (inlined — no @ aliases for node:test).
 * Run: node --test --experimental-strip-types src/lib/community/workspace-hydrate-rules.test.ts
 */
import assert from "node:assert/strict";
import { describe, it } from "node:test";

function classifyFailure(parts: {
  headerOk: boolean;
  permsOk: boolean;
  channelsOk: boolean;
}): { status: number; failed: string[] } {
  if (!parts.headerOk) return { status: 502, failed: ["header"] };
  if (!parts.permsOk) return { status: 502, failed: ["permissions"] };
  if (!parts.channelsOk) return { status: 502, failed: ["channels"] };
  return { status: 200, failed: [] };
}

describe("workspace hydrate failure policy", () => {
  it("fails closed when permissions miss", () => {
    assert.deepEqual(
      classifyFailure({ headerOk: true, permsOk: false, channelsOk: true }),
      { status: 502, failed: ["permissions"] },
    );
  });

  it("reports channels when tree fails after header+perms", () => {
    assert.deepEqual(
      classifyFailure({ headerOk: true, permsOk: true, channelsOk: false }),
      { status: 502, failed: ["channels"] },
    );
  });

  it("succeeds when all three ok", () => {
    assert.equal(
      classifyFailure({ headerOk: true, permsOk: true, channelsOk: true })
        .status,
      200,
    );
  });
});
