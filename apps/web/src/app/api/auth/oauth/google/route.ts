import { type NextRequest, NextResponse } from "next/server";

import { rateLimitAnonymous } from "@/lib/bff/rate-limit";
import { secureCookies } from "@/lib/bff/issue-session";
import {
  OAUTH_BINDING_COOKIE,
  OAUTH_BINDING_MAX_AGE,
  bindingOf,
  identityPublicUrl,
  newBindingSecret,
} from "@/lib/bff/oauth-binding";

/**
 * Starts Google sign-in (GL-ADR-071): binds the flow to this browser with an
 * HttpOnly cookie, then sends the browser to Identity, which runs the
 * authorization code + PKCE flow with Google and comes back to
 * /api/auth/oauth/complete with a one-time login code.
 */
export async function GET(req: NextRequest) {
  const retry = await rateLimitAnonymous(req.headers);
  if (retry !== null) {
    return NextResponse.redirect(new URL("/login?error=rate_limited", req.url), 303);
  }
  const secret = newBindingSecret();
  const target = new URL(`${identityPublicUrl()}/auth/oauth/google/start`);
  target.searchParams.set("binding", bindingOf(secret));

  const res = NextResponse.redirect(target, 303);
  res.cookies.set(OAUTH_BINDING_COOKIE, secret, {
    httpOnly: true,
    // Lax: the cookie must come back on the top-level redirect from Identity.
    sameSite: "lax",
    path: "/api/auth/oauth",
    secure: secureCookies(),
    maxAge: OAUTH_BINDING_MAX_AGE,
  });
  res.headers.set("Cache-Control", "no-store");
  return res;
}
