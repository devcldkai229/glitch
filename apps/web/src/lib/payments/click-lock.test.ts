// Run: cd apps/web && node --test --experimental-strip-types src/lib/payments/click-lock.test.ts
import assert from "node:assert/strict";
import { test } from "node:test";

import { createClickLock } from "./click-lock.ts";

test("a double click in the same tick starts one payment", async () => {
  const lock = createClickLock();
  let calls = 0;
  let release!: () => void;
  const pay = () => {
    calls++;
    return new Promise<void>((r) => (release = r));
  };
  assert.equal(lock.run(pay), true);
  assert.equal(lock.run(pay), false, "second click in the same tick is dropped");
  await Promise.resolve();
  assert.equal(lock.run(pay), false, "still in flight");
  assert.equal(calls, 1);
  release();
  await new Promise((r) => setTimeout(r, 0));
  assert.equal(lock.locked, false);
  assert.equal(lock.run(pay), true, "after the answer, a new click runs");
});

test("a failed run releases the lock", async () => {
  const lock = createClickLock();
  lock.run(() => Promise.reject(new Error("503")));
  await new Promise((r) => setTimeout(r, 0));
  assert.equal(lock.locked, false);
});
