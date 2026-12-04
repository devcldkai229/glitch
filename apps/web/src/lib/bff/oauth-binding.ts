/**
 * Browser binding for Google sign-in (GL-ADR-071). The BFF sets a random
 * HttpOnly cookie; Identity only ever sees SHA-256(cookie) when the flow
 * starts and the raw value when the BFF redeems the one-time login code. A
 * code stolen from a URL or planted by another site (login CSRF) is useless
 * in a browser without the cookie. Leaf module for node --test.
 */
import { createHash, randomBytes } from "node:crypto";

export const OAUTH_BINDING_COOKIE = "glitch-oauth-binding";
/** Long enough for the Google consent screen; Identity's state lives 10 min. */
export const OAUTH_BINDING_MAX_AGE = 600;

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
