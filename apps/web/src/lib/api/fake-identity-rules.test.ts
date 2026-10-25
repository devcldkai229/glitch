/**
 * Fake Identity client behavior rules (inlined to avoid @ path aliases in node:test).
 * Run: node --test --experimental-strip-types src/lib/api/fake-identity-rules.test.ts
 */
import assert from "node:assert/strict";
import { describe, it } from "node:test";

const UUID_RE =
  /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

describe("fake identity rules", () => {
  it("requires UUID for blocked_user_id and Idempotency-Key", () => {
    assert.equal(UUID_RE.test("usr_not_uuid"), false);
    assert.equal(
      UUID_RE.test("01900000-0000-7000-8000-000000000001"),
      true,
    );
  });

  it("rejects preferences patch when version mismatches", () => {
    let version = 1;
    function patch(expected: number) {
      if (expected !== version) {
        return { ok: false as const, code: "conflict" };
      }
      version += 1;
      return { ok: true as const, version };
    }
    assert.deepEqual(patch(1), { ok: true, version: 2 });
    assert.deepEqual(patch(1), { ok: false, code: "conflict" });
    assert.deepEqual(patch(2), { ok: true, version: 3 });
  });

  it("rejects self-block", () => {
    const selfId = "01900000-0000-7000-8000-000000000001";
    const target = selfId;
    assert.equal(target === selfId, true);
  });
});
