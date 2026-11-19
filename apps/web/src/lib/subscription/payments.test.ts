import assert from "node:assert/strict";
import { describe, it } from "node:test";

import { brandOf, formatCardNumber, formatExpiry, luhnOk, parseExpiry, paymentOutcomeKey } from "./payments.ts";

describe("card form helpers", () => {
  it("formats numbers and expiry while typing", () => {
    assert.equal(formatCardNumber("4242424242424242"), "4242 4242 4242 4242");
    assert.equal(formatCardNumber("3782 822463 10005"), "3782 822463 10005");
    assert.equal(formatCardNumber("42x42"), "4242");
    assert.equal(formatExpiry("0731"), "07/31");
    assert.equal(formatExpiry("1"), "1");
  });
  it("parses expiry and checks Luhn", () => {
    assert.deepEqual(parseExpiry("07/31"), { month: 7, year: 2031 });
    assert.equal(parseExpiry("7/31"), null);
    assert.equal(luhnOk("4242 4242 4242 4242"), true);
    assert.equal(luhnOk("4242 4242 4242 4241"), false);
  });
  it("detects brands", () => {
    assert.equal(brandOf("4242"), "VISA");
    assert.equal(brandOf("5555"), "MASTERCARD");
    assert.equal(brandOf("2223"), "MASTERCARD");
    assert.equal(brandOf("3782"), "AMEX");
    assert.equal(brandOf("3530"), "JCB");
    assert.equal(brandOf("9704"), "NAPAS");
    assert.equal(brandOf("1234"), null);
  });
  it("maps payment outcomes to messages", () => {
    assert.equal(paymentOutcomeKey({ status: "SUCCEEDED" }), "checkout.succeeded");
    assert.equal(paymentOutcomeKey({ status: "FAILED", failure_code: "insufficient_funds" }), "checkout.insufficientFunds");
    assert.equal(paymentOutcomeKey({ status: "FAILED", failure_code: "card_declined" }), "checkout.declined");
    assert.equal(paymentOutcomeKey({ status: "EXPIRED" }), "checkout.expired");
  });
});
