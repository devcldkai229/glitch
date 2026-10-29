/**
 * Pure helpers mirrored from validation.ts / onboarding (no path aliases — node:test).
 * Run: node --test --experimental-strip-types src/lib/profile/validation.test.ts
 */
import assert from "node:assert/strict";
import { describe, it } from "node:test";

const BIO_MAX = 280;

function normalizeHandle(raw: string): string {
  return raw.trim().toLowerCase().replace(/[^a-z0-9_]/g, "");
}

function validateHandleFormat(raw: string): string | null {
  const normalized = normalizeHandle(raw);
  if (normalized.length < 3) return "At least 3 characters";
  if (normalized.length > 32) return "Keep it under 32 characters";
  if (!/^[a-z0-9_]+$/.test(normalized)) {
    return "Only letters, numbers, and underscores";
  }
  return null;
}

function validateBio(raw: string): string | null {
  if (raw.length > BIO_MAX) return `Keep it under ${BIO_MAX} characters`;
  return null;
}

function visibilityLabel(v: string): string {
  switch (v) {
    case "PUBLIC":
      return "Public";
    case "PRIVATE":
      return "Private";
    case "UNLISTED":
      return "Unlisted";
    default:
      return v;
  }
}

describe("profile validation helpers", () => {
  it("normalizes handles to lowercase alphanumerics and underscore", () => {
    assert.equal(normalizeHandle("Alex_Morgan"), "alex_morgan");
    assert.equal(normalizeHandle(" Bad-Handle! "), "badhandle");
  });

  it("rejects short handles after normalization", () => {
    assert.ok(validateHandleFormat("ab"));
    assert.equal(validateHandleFormat("alexmorgan"), null);
  });

  it("enforces bio max length", () => {
    assert.equal(validateBio("hello"), null);
    assert.ok(validateBio("x".repeat(BIO_MAX + 1)));
  });

  it("labels visibility enums", () => {
    assert.equal(visibilityLabel("PUBLIC"), "Public");
    assert.equal(visibilityLabel("PRIVATE"), "Private");
    assert.equal(visibilityLabel("UNLISTED"), "Unlisted");
  });
});
