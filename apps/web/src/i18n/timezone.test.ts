// Run: cd apps/web && node --test --experimental-strip-types src/i18n/timezone.test.ts
import assert from "node:assert/strict";
import { test } from "node:test";

import { DEFAULT_TIME_ZONE, isTimeZone } from "./config.ts";
import { currentTimeZone } from "./now.ts";

test("accepts IANA zones and refuses junk", () => {
  assert.equal(isTimeZone("Asia/Ho_Chi_Minh"), true);
  assert.equal(isTimeZone("America/New_York"), true);
  assert.equal(isTimeZone("Mars/Base"), false);
  assert.equal(isTimeZone(""), false);
  assert.equal(isTimeZone("Asia/Ho_Chi_Minh; drop"), false);
  assert.equal(isTimeZone(42), false);
});

test("defaults to Vietnam time outside the browser", () => {
  assert.equal(currentTimeZone(), DEFAULT_TIME_ZONE);
  assert.equal(DEFAULT_TIME_ZONE, "Asia/Ho_Chi_Minh");
});

test("a UTC instant late in the evening is the next day in Vietnam", () => {
  const iso = "2026-11-20T18:30:00Z"; // 01:30 on the 21st in UTC+7
  const fmt = (tz: string) =>
    new Intl.DateTimeFormat("en-CA", { timeZone: tz, year: "numeric", month: "2-digit", day: "2-digit" }).format(new Date(iso));
  assert.equal(fmt("UTC"), "2026-11-20");
  assert.equal(fmt(DEFAULT_TIME_ZONE), "2026-11-21");
});
