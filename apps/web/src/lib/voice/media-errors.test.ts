import assert from "node:assert/strict";
import { test } from "node:test";

import { classifyMediaError, isMissingSavedDevice } from "./media-errors.ts";

const ok = { secure: true, hasMediaDevices: true };
const err = (name: string) => Object.assign(new Error(name), { name });

test("microphone / camera failures", () => {
  assert.equal(classifyMediaError(err("NotAllowedError"), "mic", ok), "denied");
  assert.equal(classifyMediaError(err("SecurityError"), "camera", ok), "denied");
  assert.equal(classifyMediaError(err("NotReadableError"), "mic", ok), "busy");
  assert.equal(classifyMediaError(err("AbortError"), "camera", ok), "busy");
  assert.equal(classifyMediaError(err("NotFoundError"), "mic", ok), "none");
  assert.equal(classifyMediaError(err("OverconstrainedError"), "mic", ok), "none");
  assert.equal(classifyMediaError(new TypeError("x"), "mic", ok), "unknown");
  assert.equal(classifyMediaError(undefined, "mic", ok), "unknown");
});

test("screen picker cancel is not an error", () => {
  assert.equal(classifyMediaError(err("NotAllowedError"), "display", ok), "cancelled");
  assert.equal(classifyMediaError(err("AbortError"), "display", ok), "cancelled");
});

test("insecure context wins (HTTP on a LAN IP)", () => {
  assert.equal(classifyMediaError(err("NotAllowedError"), "mic", { secure: false, hasMediaDevices: false }), "insecure");
  assert.equal(classifyMediaError(new TypeError("undefined"), "camera", { secure: true, hasMediaDevices: false }), "insecure");
});

test("saved device missing", () => {
  assert.ok(isMissingSavedDevice(err("OverconstrainedError")));
  assert.ok(!isMissingSavedDevice(err("NotAllowedError")));
});
