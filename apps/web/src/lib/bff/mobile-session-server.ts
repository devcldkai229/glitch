import { createHash, randomBytes } from "node:crypto";

import { decode, encode, type JWT } from "next-auth/jwt";
import { NextResponse } from "next/server";

import { authOptions } from "@/lib/auth";
import { SESSION_MAX_AGE } from "@/lib/bff/issue-session";
import { isMobileSessionShape, MOBILE_SESSION_HEADER } from "@/lib/bff/mobile-session";
import { challengeMatches } from "@/lib/bff/oauth-binding";
import { bffRedis } from "@/lib/bff/rate-limit";

/**
 * Server side of the mobile session (GL-ADR-069). The JWE is the NextAuth
 * session token: the app stores it opaque; only this module decrypts it.
 * Never log the session value or anything inside it.
 */

export type MobileSessionBody = {
  ok: true;
  session: string;
  expires_at: number | null;
  user: { id: string | null; handle: string | null; onboarding_completed: boolean };
};

export function sessionBody(session: string, token: JWT): MobileSessionBody {
  return {
    ok: true,
    session,
    expires_at: typeof token.accessTokenExpires === "number" ? token.accessTokenExpires : null,
    user: {
      id: typeof token.userId === "string" ? token.userId : null,
      handle: typeof token.handle === "string" ? token.handle : null,
      onboarding_completed: token.onboardingCompleted === true,
    },
  };
}

export function noStoreJson(body: unknown, status = 200, headers: Record<string, string> = {}) {
  return NextResponse.json(body, { status, headers: { "Cache-Control": "no-store", ...headers } });
}

/** Decrypts the session from the request header; null when absent, forged or expired. */
export async function readMobileSession(req: Request): Promise<{ raw: string; token: JWT } | null> {
  const raw = req.headers.get(MOBILE_SESSION_HEADER);
  if (!isMobileSessionShape(raw)) return null;
  const token = await decodeMobileSession(raw);
  return token ? { raw, token } : null;
}

export async function decodeMobileSession(raw: string): Promise<JWT | null> {
  const secret = process.env.NEXTAUTH_SECRET;
  if (!secret) return null;
  try {
    // decode() verifies the encryption and the exp claim.
    return await decode({ token: raw, secret });
  } catch {
    return null;
  }
}

export async function encodeMobileSession(token: JWT): Promise<string> {
  const secret = process.env.NEXTAUTH_SECRET;
  if (!secret) throw new Error("mobile_session_unavailable");
  return encode({ token, secret, maxAge: SESSION_MAX_AGE });
}

export type RefreshOutcome = { kind: "ok"; token: JWT } | { kind: "signed_out" } | { kind: "retry" };

/**
 * Same rules as the web's `jwt` callback (lib/auth.ts): ends a session that
 * was revoked from another device, refreshes ahead of expiry, and treats a
 * rejected refresh as signed out. A transient Identity failure keeps the
 * old session (retry), so a flaky network never signs the user out.
 */
export async function refreshMobileToken(token: JWT): Promise<RefreshOutcome> {
  const jwt = authOptions.callbacks?.jwt;
  if (!jwt) return { kind: "retry" };
  const next = await jwt({ token } as Parameters<typeof jwt>[0]);
  if (next.error === "RefreshRetry") return { kind: "retry" };
  if (!next.accessToken || !next.refreshToken) return { kind: "signed_out" };
  return { kind: "ok", token: next };
}

// --- One-time codes for Google sign-in (the browser hands the app a code) ---

const CODE_TTL_SEC = 60;
const codeKey = (code: string) => `mob:oc:${createHash("sha256").update(code).digest("hex")}`;

/** Stores the session under a fresh one-time code; null when Redis is unavailable. */
export async function issueMobileCode(session: string, challenge: string): Promise<string | null> {
  const redis = bffRedis();
  if (!redis) return null;
  const code = randomBytes(32).toString("base64url");
  try {
    const ok = await redis.set(codeKey(code), JSON.stringify({ s: session, c: challenge }), "EX", CODE_TTL_SEC, "NX");
    return ok === "OK" ? code : null;
  } catch {
    return null;
  }
}

/**
 * Redeems a code once (GETDEL) for the app holding the verifier. Null when
 * the code is unknown, used or expired, or the verifier does not match (the
 * code is gone either way: a wrong guess burns it).
 */
export async function redeemMobileCode(code: string, verifier: string): Promise<string | null | "unavailable"> {
  const redis = bffRedis();
  if (!redis) return "unavailable";
  let raw: string | null;
  try {
    raw = await redis.getdel(codeKey(code));
  } catch {
    return "unavailable";
  }
  if (!raw) return null;
  try {
    const v = JSON.parse(raw) as { s?: unknown; c?: unknown };
    if (typeof v.s !== "string" || typeof v.c !== "string") return null;
    return challengeMatches(verifier, v.c) ? v.s : null;
  } catch {
    return null;
  }
}

// --- Pending Google sign-ins waiting for the user's confirmation ---
//
// A flow started from a link someone else sent would otherwise hand a code
// straight to whatever app owns the custom scheme on this phone. The browser
// first shows "Sign in to the GLITCH app on this device as @handle?"; only a
// same-origin POST from that page issues the code (security review
// 2026-12-18). Verified App Links replace the custom scheme in production.

export const OAUTH_PENDING_COOKIE = "glitch-oauth-pending";
export const PENDING_TTL_SEC = 300;
const pendingKey = (id: string) => `mob:pc:${createHash("sha256").update(id).digest("hex")}`;

type Pending = { s: string; c: string; h: string | null };

/** Parks the session for confirmation; returns the pending id (cookie value) or null. */
export async function parkPendingSignIn(session: string, challenge: string, handle: string | null): Promise<string | null> {
  const redis = bffRedis();
  if (!redis) return null;
  const id = randomBytes(32).toString("base64url");
  try {
    const value: Pending = { s: session, c: challenge, h: handle };
    const ok = await redis.set(pendingKey(id), JSON.stringify(value), "EX", PENDING_TTL_SEC, "NX");
    return ok === "OK" ? id : null;
  } catch {
    return null;
  }
}

function parsePending(raw: string | null): Pending | null {
  if (!raw) return null;
  try {
    const v = JSON.parse(raw) as Partial<Pending>;
    return typeof v.s === "string" && typeof v.c === "string" ? { s: v.s, c: v.c, h: typeof v.h === "string" ? v.h : null } : null;
  } catch {
    return null;
  }
}

/** The handle shown on the confirmation page (null when unknown or expired). */
export async function peekPendingSignIn(id: string): Promise<{ handle: string | null } | null> {
  const redis = bffRedis();
  if (!redis) return null;
  try {
    const p = parsePending(await redis.get(pendingKey(id)));
    return p ? { handle: p.h } : null;
  } catch {
    return null;
  }
}

/** Takes the pending sign-in once (GETDEL). */
export async function takePendingSignIn(id: string): Promise<{ session: string; challenge: string } | null> {
  const redis = bffRedis();
  if (!redis) return null;
  try {
    const p = parsePending(await redis.getdel(pendingKey(id)));
    return p ? { session: p.s, challenge: p.c } : null;
  } catch {
    return null;
  }
}

