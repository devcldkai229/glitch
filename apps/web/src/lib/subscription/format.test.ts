/**
 * Run: node --test --experimental-strip-types src/lib/subscription/format.test.ts
 */
import assert from "node:assert/strict";
import { describe, it } from "node:test";

import {
  formatMinorCurrency,
  formatStorageMb,
  sumInvoiceLines,
} from "./format.ts";

describe("subscription format", () => {
  it("formats minor currency", () => {
    assert.equal(formatMinorCurrency(1200, "USD"), "$12.00");
  });

  it("formats storage", () => {
    assert.equal(formatStorageMb(1024), "1 GB");
    assert.equal(formatStorageMb(500), "500 MB");
  });

  it("sums invoice lines", () => {
    assert.equal(
      sumInvoiceLines([{ amountMinor: 100 }, { amountMinor: 50 }]),
      150,
    );
  });
});
