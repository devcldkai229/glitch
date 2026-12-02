import assert from "node:assert/strict";
import { describe, it } from "node:test";

import { activeTypers } from "./typing-store.ts";

describe("activeTypers", () => {
  it("keeps unexpired signals, oldest first, without the viewer", () => {
    const now = 10_000;
    const entries = { a: now + 5_000, b: now + 1_000, me: now + 4_000, gone: now - 1 };
    assert.deepEqual(activeTypers(entries, now, "me"), ["b", "a"]);
    assert.deepEqual(activeTypers(undefined, now), []);
  });
});
