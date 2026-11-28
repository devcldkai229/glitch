import assert from "node:assert/strict";
import { test } from "node:test";

import { DEFAULT_PREFS, isTypingTarget, isValidPttKey, mouseCode, parsePrefs } from "./prefs.ts";

test("parsePrefs falls back to defaults and drops bad fields", () => {
  assert.deepEqual(parsePrefs(null), DEFAULT_PREFS);
  assert.deepEqual(parsePrefs("{not json"), DEFAULT_PREFS);
  const p = parsePrefs(JSON.stringify({ inputMode: "ptt", pttKey: "KeyB", pttReleaseMs: 9999, sounds: false, inputDeviceId: 5 }));
  assert.equal(p.inputMode, "ptt");
  assert.equal(p.pttKey, "KeyB");
  assert.equal(p.pttReleaseMs, DEFAULT_PREFS.pttReleaseMs);
  assert.equal(p.sounds, false);
  assert.equal(p.inputDeviceId, null);
  assert.equal(parsePrefs(JSON.stringify({ pttKey: "Escape" })).pttKey, "KeyV");
});

test("push-to-talk keys and targets", () => {
  assert.ok(isValidPttKey("KeyV"));
  assert.ok(isValidPttKey("Mouse4"));
  assert.ok(!isValidPttKey("Enter"));
  assert.equal(mouseCode(0), null);
  assert.equal(mouseCode(2), null);
  assert.equal(mouseCode(3), "Mouse4");
  assert.equal(isTypingTarget({ tagName: "TEXTAREA" } as unknown as EventTarget), true);
  assert.equal(isTypingTarget({ tagName: "DIV", isContentEditable: true } as unknown as EventTarget), true);
  assert.equal(isTypingTarget({ tagName: "BUTTON" } as unknown as EventTarget), false);
  assert.equal(isTypingTarget(null), false);
});

test("video prefs", () => {
  const p = parsePrefs(JSON.stringify({ screenPreset: "motion", screenAudio: false, cameraDeviceId: "cam1" }));
  assert.equal(p.screenPreset, "motion");
  assert.equal(p.screenAudio, false);
  assert.equal(p.cameraDeviceId, "cam1");
  assert.equal(parsePrefs(JSON.stringify({ screenPreset: "4k" })).screenPreset, "text");
});
