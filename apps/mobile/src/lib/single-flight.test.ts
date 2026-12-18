import { test } from "node:test";
import assert from "node:assert/strict";
import { singleFlight } from "./single-flight.ts";

test("concurrent callers share one call", async () => {
  let calls = 0;
  const run = singleFlight(async () => {
    calls++;
    await new Promise((r) => setTimeout(r, 10));
    return calls;
  });
  const results = await Promise.all([run(), run(), run()]);
  assert.deepEqual(results, [1, 1, 1]);
  assert.equal(calls, 1);
});

test("a finished call lets the next one run", async () => {
  let calls = 0;
  const run = singleFlight(async () => ++calls);
  assert.equal(await run(), 1);
  assert.equal(await run(), 2);
});

test("a failed call is not cached", async () => {
  let calls = 0;
  const run = singleFlight(async () => {
    calls++;
    if (calls === 1) throw new Error("boom");
    return calls;
  });
  await assert.rejects(run());
  assert.equal(await run(), 2);
});
