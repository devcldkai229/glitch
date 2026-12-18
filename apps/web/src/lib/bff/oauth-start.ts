import { type NextRequest, NextResponse } from "next/server";

import { secureCookies } from "@/lib/bff/issue-session";
import {
  OAUTH_BINDING_COOKIE,
  OAUTH_BINDING_MAX_AGE,
  OAUTH_CLIENT_COOKIE,
  bindingOf,
  mobileClientValue,
  identityPublicUrl,
  newBindingSecret,
} from "@/lib/bff/oauth-binding";
import { rateLimitAnonymous } from "@/lib/bff/rate-limit";

/**
 * Starts Google sign-in (GL-ADR-065): binds the flow to this browser with an
 * HttpOnly cookie, then sends the browser to Identity, which runs the
 * authorization code + PKCE flow with Google and comes back to
 * /api/auth/oauth/complete with a one-time login code.
 *
 * `onRateLimited` is where a refused start lands (the web login page, or the
 * app's deep link). `mobileChallenge` marks a mobile flow: /complete hands
 * the session to the app (bound to that challenge) instead of writing the
 * web cookie (GL-ADR-069).
 */
export async function startGoogleSignIn(req: NextRequest, opts: { mobileChallenge: string | null; onRateLimited: string }) {
  const retry = await rateLimitAnonymous(req.headers);
  if (retry !== null) {
    return NextResponse.redirect(new URL(opts.onRateLimited, req.url), 303);
  }
  const secret = newBindingSecret();
  const target = new URL(`${identityPublicUrl()}/auth/oauth/google/start`);
  target.searchParams.set("binding", bindingOf(secret));

  const res = NextResponse.redirect(target, 303);
  const cookie = {
    httpOnly: true,
    // Lax: the cookie must come back on the top-level redirect from Identity.
    sameSite: "lax" as const,
    path: "/api/auth/oauth",
    secure: secureCookies(),
    maxAge: OAUTH_BINDING_MAX_AGE,
  };
  res.cookies.set(OAUTH_BINDING_COOKIE, secret, cookie);
  if (opts.mobileChallenge) res.cookies.set(OAUTH_CLIENT_COOKIE, mobileClientValue(opts.mobileChallenge), cookie);
  else res.cookies.set(OAUTH_CLIENT_COOKIE, "", { ...cookie, maxAge: 0 });
  res.headers.set("Cache-Control", "no-store");
  return res;
}
