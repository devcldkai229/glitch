import assert from "node:assert/strict";
import { describe, it } from "node:test";

import { loginFailureMessage, type LoginFailureReason } from "./login.ts";

describe("loginFailureMessage", () => {
  const cases: [LoginFailureReason, string][] = [
    ["invalid_credentials", "Invalid email or password."],
    ["unconfirmed", "Confirm your email before signing in."],
    ["rate_limited", "Too many attempts. Try again later."],
    ["unavailable", "Sign in is temporarily unavailable."],
    ["not_connected", "Sign in is not connected yet."],
    ["invalid_input", "Invalid email or password."],
  ];

  for (const [reason, msg] of cases) {
    it(`maps ${reason}`, () => {
      assert.equal(loginFailureMessage(reason), msg);
    });
  }
});
