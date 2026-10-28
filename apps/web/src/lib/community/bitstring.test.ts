/**
 * Run: node --test --experimental-strip-types src/lib/community/bitstring.test.ts
 */
import assert from "node:assert/strict";
import { describe, it } from "node:test";
import {
  BitstringError,
  PERMISSION_BIT_ORDER,
  PERMISSION_BIT_WIDTH,
  bitStringFromPermissionBits,
  permissionBitsFromBitString,
} from "./bitstring.ts";
import { ALL_PERMISSION_BITS } from "./permissions.ts";

describe("permission bitstring", () => {
  it("PERMISSION_BIT_ORDER matches ALL_PERMISSION_BITS", () => {
    assert.deepEqual([...PERMISSION_BIT_ORDER], [...ALL_PERMISSION_BITS]);
  });

  it("round-trips empty → 128 zeros", () => {
    const s = bitStringFromPermissionBits([]);
    assert.equal(s.length, PERMISSION_BIT_WIDTH);
    assert.equal(s, "0".repeat(PERMISSION_BIT_WIDTH));
    assert.deepEqual(permissionBitsFromBitString(s), []);
  });

  it("sets bit 0 VIEW_CHANNEL as leftmost 1", () => {
    const s = bitStringFromPermissionBits(["VIEW_CHANNEL"]);
    assert.equal(s[0], "1");
    assert.equal(s.slice(1), "0".repeat(PERMISSION_BIT_WIDTH - 1));
    assert.deepEqual(permissionBitsFromBitString(s), ["VIEW_CHANNEL"]);
  });

  it("round-trips ADMINISTRATOR at index 24", () => {
    const s = bitStringFromPermissionBits(["ADMINISTRATOR"]);
    assert.equal(s[24], "1");
    assert.deepEqual(permissionBitsFromBitString(s), ["ADMINISTRATOR"]);
  });

  it("round-trips all named bits", () => {
    const s = bitStringFromPermissionBits(ALL_PERMISSION_BITS);
    assert.deepEqual(permissionBitsFromBitString(s), [...ALL_PERMISSION_BITS]);
  });

  it("left-pads short strings like Go Scan", () => {
    assert.deepEqual(permissionBitsFromBitString("1"), []);
    assert.deepEqual(permissionBitsFromBitString("1" + "0".repeat(127)), [
      "VIEW_CHANNEL",
    ]);
  });

  it("rejects overlong and invalid chars", () => {
    assert.throws(
      () => permissionBitsFromBitString("0".repeat(129)),
      BitstringError,
    );
    assert.throws(() => permissionBitsFromBitString("01x0"), BitstringError);
  });
});
