/**
 * Mobile session carrier (GL-ADR-069, contracts/mobile-session.md).
 *
 * The mobile app holds the same encrypted NextAuth session (JWE) the web keeps
 * in its HttpOnly cookie and sends it as `X-Glitch-Mobile-Session`. The
 * middleware turns that header into the session cookie for the one request,
 * so every BFF route reads it through getServerSession unchanged. The app
 * cannot read the tokens inside: only the BFF holds NEXTAUTH_SECRET.
 *
 * Leaf module (imports only the leaf cookie helpers) so node --test runs it.
 */

import { chunkSessionToken, sessionCookieName } from "../nextauth-cookie.ts";

export const MOBILE_SESSION_HEADER = "x-glitch-mobile-session";

/** A NextAuth session JWE is a few KB; anything larger is refused unread. */
export const MAX_MOBILE_SESSION_LENGTH = 16 * 1024;

/** Compact JWE: header.encryptedKey(empty for "dir").iv.ciphertext.tag */
const JWE_SHAPE = /^[A-Za-z0-9_-]+\.[A-Za-z0-9_-]*\.[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+$/;

const SESSION_COOKIE = /^(__Secure-)?next-auth\.session-token(\.\d+)?$/;

export function isMobileSessionShape(value: string | null | undefined): value is string {
  return typeof value === "string" && value.length > 0 && value.length <= MAX_MOBILE_SESSION_LENGTH && JWE_SHAPE.test(value);
}

function cookiePairs(header: string | null): { name: string; raw: string }[] {
  if (!header) return [];
  return header
    .split(";")
    .map((part) => part.trim())
    .filter(Boolean)
    .map((raw) => ({ name: raw.split("=", 1)[0].trim(), raw }));
}

/** True when the request already carries a NextAuth session cookie (or a chunk). */
export function hasSessionCookie(cookieHeader: string | null): boolean {
  return cookiePairs(cookieHeader).some((c) => SESSION_COOKIE.test(c.name));
}

/** The request cookie header with the session added (chunked like next-auth). */
export function mobileCookieHeader(existing: string | null, jwe: string, secure: boolean): string {
  const kept = cookiePairs(existing)
    .filter((c) => !SESSION_COOKIE.test(c.name))
    .map((c) => c.raw);
  const session = chunkSessionToken(sessionCookieName(secure), jwe).map((p) => `${p.name}=${p.value}`);
  return [...kept, ...session].join("; ");
}

export type MobileDecision =
  | { kind: "pass" }
  | { kind: "reject"; status: 400 | 401; error: "invalid_input" | "unauthorized"; message: string }
  | { kind: "rewrite"; cookie: string };

/**
 * What the middleware does with one /api request:
 * - no header, or a /api/mobile/* route (those read the header themselves): pass;
 * - a NextAuth route (/api/auth/*): 400. Those use the refreshing authOptions
 *   and answer with Set-Cookie: a rotation there would never reach the app's
 *   stored session, and the next refresh would replay the old token;
 * - header and a session cookie together: 400 (one credential per request);
 * - malformed or oversized header: 401;
 * - otherwise: rewrite the cookie header. The route still decrypts and
 *   checks the session; a forged value reads as signed out.
 */
export function decideMobileRequest(
  pathname: string,
  header: string | null,
  cookieHeader: string | null,
  secure: boolean,
): MobileDecision {
  if (header === null || pathname === "/api/mobile" || pathname.startsWith("/api/mobile/")) return { kind: "pass" };
  if (pathname === "/api/auth" || pathname.startsWith("/api/auth/")) {
    return { kind: "reject", status: 400, error: "invalid_input", message: "Use /api/mobile/session routes" };
  }
  if (hasSessionCookie(cookieHeader)) {
    return { kind: "reject", status: 400, error: "invalid_input", message: "Send either the mobile session or the session cookie" };
  }
  if (!isMobileSessionShape(header)) {
    return { kind: "reject", status: 401, error: "unauthorized", message: "Sign in required" };
  }
  return { kind: "rewrite", cookie: mobileCookieHeader(cookieHeader, header, secure) };
}

/** The custom URL scheme the app registers (app.json "scheme"). */
export function mobileScheme(value: string | undefined = process.env.MOBILE_APP_SCHEME): string {
  const v = (value ?? "").trim();
  return /^[a-z][a-z0-9+.-]{1,30}$/.test(v) ? v : "glitch";
}
