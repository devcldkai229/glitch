import assert from "node:assert/strict";
import { test } from "node:test";
import { BitstringError, PERMISSION_BIT_ORDER, PERMISSION_BIT_WIDTH, bitStringFromPermissionBits, permissionBitSetFromBitString, permissionBitsFromBitString } from "./bitstring.ts";

test("round-trips every known bit", () => {
  const s = bitStringFromPermissionBits(PERMISSION_BIT_ORDER);
  assert.equal(s.length, PERMISSION_BIT_WIDTH);
  assert.deepEqual(permissionBitsFromBitString(s), [...PERMISSION_BIT_ORDER]);
});

test("bit 0 is the leftmost character", () => {
  const s = bitStringFromPermissionBits(["VIEW_CHANNEL", "MANAGE_COMMUNITY"]);
  assert.equal(s[0], "1");
  assert.ok(permissionBitSetFromBitString(s).has("MANAGE_COMMUNITY"));
});

test("rejects garbage", () => {
  assert.throws(() => permissionBitsFromBitString("10x"), BitstringError);
  assert.throws(() => permissionBitsFromBitString("1".repeat(PERMISSION_BIT_WIDTH + 1)), BitstringError);
});
