import assert from "node:assert/strict";
import { createHash } from "node:crypto";
import { describe, it } from "node:test";

import { bindingOf, isLoginCode, newBindingSecret } from "./oauth-binding.ts";

describe("oauth binding", () => {
  it("secrets are random 43-char base64url values", () => {
    const a = newBindingSecret();
    assert.match(a, /^[A-Za-z0-9_-]{43}$/);
    assert.notEqual(a, newBindingSecret());
  });

  it("binding is base64url(SHA-256(secret)) and never the secret itself", () => {
    const s = newBindingSecret();
    const b = bindingOf(s);
    assert.equal(b, createHash("sha256").update(s).digest("base64url"));
    assert.match(b, /^[A-Za-z0-9_-]{43}$/);
    assert.notEqual(b, s);
  });

  it("accepts only well-formed login codes", () => {
    assert.ok(isLoginCode("a".repeat(43)));
    assert.ok(!isLoginCode(null));
    assert.ok(!isLoginCode("a".repeat(42)));
    assert.ok(!isLoginCode(`${"a".repeat(42)}/`));
  });
});
