/**
 * Browser binding for Google sign-in (GL-ADR-065). The BFF sets a random
 * HttpOnly cookie; Identity only ever sees SHA-256(cookie) when the flow
 * starts and the raw value when the BFF redeems the one-time login code. A
 * code stolen from a URL or planted by another site (login CSRF) is useless
 * in a browser without the cookie. Leaf module for node --test.
 */
import { createHash, randomBytes, timingSafeEqual } from "node:crypto";

export const OAUTH_BINDING_COOKIE = "glitch-oauth-binding";
/** Long enough for the Google consent screen; Identity's state lives 10 min. */
export const OAUTH_BINDING_MAX_AGE = 600;
/** Set by /api/mobile/oauth/google/start: the flow ends in the app, not on /app. */
export const OAUTH_CLIENT_COOKIE = "glitch-oauth-client";

export function newBindingSecret(): string {
  return randomBytes(32).toString("base64url");
}

/** base64url(SHA-256(secret)), 43 characters, as Identity expects. */
export function bindingOf(secret: string): string {
  return createHash("sha256").update(secret).digest("base64url");
}

/** The public Identity origin the browser is sent to (not the internal URL). */
export function identityPublicUrl(): string {
  return (process.env.IDENTITY_PUBLIC_URL || "http://localhost:8081").replace(/\/$/, "");
}

/** One-time login codes are 43 base64url characters. */
export function isLoginCode(code: string | null): code is string {
  return code !== null && /^[A-Za-z0-9_-]{43}$/.test(code);
}

/**
 * Mobile PKCE-style binding (RFC 8252 §8.1): the app keeps a random verifier
 * and sends base64url(SHA-256(verifier)) when it starts Google sign-in. Only
 * the app that started the flow can redeem the code that comes back on the
 * custom scheme, even if another app registered the same scheme.
 */
export function isChallenge(v: string | null | undefined): v is string {
  return typeof v === "string" && /^[A-Za-z0-9_-]{43}$/.test(v);
}

export function isVerifier(v: unknown): v is string {
  return typeof v === "string" && /^[A-Za-z0-9_-]{43,128}$/.test(v);
}

/** Cookie value for a mobile flow: "m." + challenge. */
export function mobileClientValue(challenge: string): string {
  return `m.${challenge}`;
}

/** The challenge of a mobile flow, or null for a web flow. */
export function mobileChallengeOf(cookie: string | undefined): string | null {
  if (!cookie || !cookie.startsWith("m.")) return null;
  const c = cookie.slice(2);
  return isChallenge(c) ? c : null;
}

/** True when base64url(SHA-256(verifier)) equals the challenge (constant time). */
export function challengeMatches(verifier: string, challenge: string): boolean {
  const a = Buffer.from(createHash("sha256").update(verifier).digest("base64url"));
  const b = Buffer.from(challenge);
  return a.length === b.length && timingSafeEqual(a, b);
}
