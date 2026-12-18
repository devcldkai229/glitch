import { type NextRequest, NextResponse } from "next/server";

import { prepareSession, secureCookies, writeSessionCookies } from "@/lib/bff/issue-session";
import { mobileScheme } from "@/lib/bff/mobile-session";
import { OAUTH_PENDING_COOKIE, parkPendingSignIn, PENDING_TTL_SEC } from "@/lib/bff/mobile-session-server";
import { OAUTH_BINDING_COOKIE, OAUTH_CLIENT_COOKIE, isLoginCode, mobileChallengeOf } from "@/lib/bff/oauth-binding";
import { identityUrl } from "@/lib/identity-url";

/**
 * Finishes Google sign-in: redeems Identity's one-time login code server-side
 * with this browser's binding cookie, writes the NextAuth session and lands
 * on /app (or onboarding). Any failure goes back to /login?error=oauth_failed;
 * the binding cookie is cleared either way.
 *
 * Mobile flow (GL-ADR-069): when /api/mobile/oauth/google/start set the
 * client cookie, no web cookie is written. The session is parked (5 min) and
 * the browser shows /api/mobile/oauth/confirm; after the user confirms, it
 * returns to `glitch://auth?code=…` (one-time, 60 s, bound to the app's PKCE
 * challenge) and the app redeems it with its verifier at
 * /api/mobile/session/exchange.
 */
export async function GET(req: NextRequest) {
  const code = req.nextUrl.searchParams.get("code");
  const proof = req.cookies.get(OAUTH_BINDING_COOKIE)?.value ?? "";
  const challenge = mobileChallengeOf(req.cookies.get(OAUTH_CLIENT_COOKIE)?.value);
  const mobile = challenge !== null;
  const secret = process.env.NEXTAUTH_SECRET;

  const fail = (reason: "oauth_failed" | "unavailable") => {
    const target = mobile ? new URL(`${mobileScheme()}://auth?error=${reason}`) : new URL(`/login?error=${reason}`, req.url);
    const res = NextResponse.redirect(target, 303);
    clearBinding(res);
    res.headers.set("Cache-Control", "no-store");
    return res;
  };

  if (!secret) return fail("unavailable");
  if (!isLoginCode(code) || !proof) return fail("oauth_failed");

  let tokens: { access_token?: string; refresh_token?: string; expires_in?: number };
  try {
    const idRes = await fetch(identityUrl("/auth/oauth/exchange"), {
      method: "POST",
      headers: { "Content-Type": "application/json", Accept: "application/json" },
      body: JSON.stringify({ code, proof }),
      signal: AbortSignal.timeout(15_000),
    });
    if (!idRes.ok) return fail(idRes.status >= 500 ? "unavailable" : "oauth_failed");
    tokens = (await idRes.json()) as typeof tokens;
  } catch {
    return fail("unavailable");
  }
  if (!tokens.access_token || !tokens.refresh_token) return fail("unavailable");

  const { jwt, me } = await prepareSession(
    { access_token: tokens.access_token, refresh_token: tokens.refresh_token, expires_in: tokens.expires_in },
    req.headers.get("user-agent"),
    secret,
  );

  if (challenge) {
    // The user confirms on /api/mobile/oauth/confirm before any code is issued.
    const pending = await parkPendingSignIn(jwt, challenge, me?.handle ?? null);
    if (!pending) return fail("unavailable");
    const res = NextResponse.redirect(new URL("/api/mobile/oauth/confirm", req.url), 303);
    clearBinding(res);
    res.cookies.set(OAUTH_PENDING_COOKIE, pending, {
      httpOnly: true,
      sameSite: "lax",
      path: "/api/mobile/oauth",
      secure: secureCookies(),
      maxAge: PENDING_TTL_SEC,
    });
    res.headers.set("Cache-Control", "no-store");
    return res;
  }

  const dest = me?.onboardingCompleted ? "/app" : "/onboarding";
  const res = NextResponse.redirect(new URL(dest, req.url), 303);
  writeSessionCookies(res, jwt, me);
  clearBinding(res);
  res.headers.set("Cache-Control", "no-store");
  return res;
}

function clearBinding(res: NextResponse) {
  for (const name of [OAUTH_BINDING_COOKIE, OAUTH_CLIENT_COOKIE]) {
    res.cookies.set(name, "", {
      httpOnly: true,
      sameSite: "lax",
      path: "/api/auth/oauth",
      secure: secureCookies(),
      maxAge: 0,
    });
  }
}
