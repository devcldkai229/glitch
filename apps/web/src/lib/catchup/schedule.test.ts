import assert from "node:assert/strict";
import { test } from "node:test";

import { deliverySlots, shiftDate, todayIn, validDate } from "./schedule.ts";

test("delivery slots are every 15 minutes up to 23:45", () => {
  const slots = deliverySlots();
  assert.equal(slots.length, 96);
  assert.equal(slots[0], "00:00");
  assert.equal(slots[30], "07:30");
  assert.equal(slots.at(-1), "23:45");
});

test("dates: validation, shifting across months, today in a zone", () => {
  assert.equal(validDate("2026-12-07"), "2026-12-07");
  assert.equal(validDate("2026-02-30"), null);
  assert.equal(validDate("../etc"), null);
  assert.equal(validDate(null), null);
  assert.equal(shiftDate("2026-12-31", 1), "2027-01-01");
  assert.equal(shiftDate("2026-03-01", -1), "2026-02-28");
  const at = new Date("2026-12-06T20:00:00Z");
  assert.equal(todayIn("Asia/Ho_Chi_Minh", at), "2026-12-07");
  assert.equal(todayIn("UTC", at), "2026-12-06");
  assert.equal(todayIn("Mars/Base", at), "2026-12-06");
});
