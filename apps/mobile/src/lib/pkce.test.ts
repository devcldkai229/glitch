import { test } from "node:test";
import assert from "node:assert/strict";
import { createHash } from "node:crypto";
import { base64Url, parseAuthReturn, verifierFrom } from "./pkce.ts";

test("base64url matches Node for every padding case", () => {
  for (const len of [0, 1, 2, 3, 31, 32, 33]) {
    const bytes = new Uint8Array(len).map((_, i) => (i * 37 + 11) & 255);
    assert.equal(base64Url(bytes), Buffer.from(bytes).toString("base64url"));
  }
});

test("verifier is 43 chars and its S256 challenge is 43 chars", () => {
  const v = verifierFrom(new Uint8Array(32).fill(7));
  assert.match(v, /^[A-Za-z0-9_-]{43}$/);
  const challenge = base64Url(createHash("sha256").update(v).digest());
  assert.equal(challenge.length, 43);
});

test("verifier refuses short randomness", () => {
  assert.throws(() => verifierFrom(new Uint8Array(16)));
});

test("auth return: code, error, junk", () => {
  const code = "a".repeat(43);
  assert.deepEqual(parseAuthReturn(`glitch://auth?code=${code}`), { code });
  assert.deepEqual(parseAuthReturn("glitch://auth?error=cancelled"), { error: "cancelled" });
  assert.deepEqual(parseAuthReturn("glitch://auth?code=short"), { error: "oauth_failed" });
  assert.deepEqual(parseAuthReturn("glitch://auth?error=<script>"), { error: "oauth_failed" });
});
