import assert from "node:assert/strict";
import { describe, it } from "node:test";

import { deviceLabel, newSessionId, sessionHash } from "./session-device.ts";

describe("session device helpers", () => {
  it("mints random ids and 64-hex hashes", () => {
    const a = newSessionId();
    assert.notEqual(a, newSessionId());
    assert.match(sessionHash(a), /^[0-9a-f]{64}$/);
    assert.equal(sessionHash(a), sessionHash(a));
  });
  it("labels devices coarsely", () => {
    assert.equal(deviceLabel("Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 Chrome/131.0 Safari/537.36"), "Chrome on Windows");
    assert.equal(deviceLabel("Mozilla/5.0 (Windows NT 10.0) AppleWebKit/537.36 Chrome/131.0 Safari/537.36 Edg/131.0"), "Edge on Windows");
    assert.equal(deviceLabel("GLITCH-Mobile/1.0.0 (Android 14; Pixel 7)"), "GLITCH app on Android");
    assert.equal(deviceLabel("Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X) AppleWebKit/605.1.15 Version/18.0 Mobile/15E148 Safari/604.1"), "Safari on iOS");
    assert.equal(deviceLabel(null), "Browser");
  });
});
