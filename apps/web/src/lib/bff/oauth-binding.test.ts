import assert from "node:assert/strict";
import { createHash } from "node:crypto";
import { describe, it } from "node:test";

import {
  bindingOf,
  challengeMatches,
  isChallenge,
  isLoginCode,
  isVerifier,
  mobileChallengeOf,
  mobileClientValue,
  newBindingSecret,
} from "./oauth-binding.ts";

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

describe("mobile PKCE binding", () => {
  const verifier = "v".repeat(64);
  const challenge = createHash("sha256").update(verifier).digest("base64url");

  it("matches only the verifier that made the challenge", () => {
    assert.ok(challengeMatches(verifier, challenge));
    assert.ok(!challengeMatches("w".repeat(64), challenge));
    assert.ok(!challengeMatches(verifier, challenge.slice(1)));
  });

  it("reads the challenge only from a mobile client cookie", () => {
    assert.equal(mobileChallengeOf(mobileClientValue(challenge)), challenge);
    assert.equal(mobileChallengeOf("mobile"), null);
    assert.equal(mobileChallengeOf("m.short"), null);
    assert.equal(mobileChallengeOf(undefined), null);
  });

  it("checks challenge and verifier shapes", () => {
    assert.ok(isChallenge(challenge));
    assert.ok(!isChallenge("x"));
    assert.ok(isVerifier(verifier));
    assert.ok(!isVerifier("short"));
    assert.ok(!isVerifier(42));
  });
});
