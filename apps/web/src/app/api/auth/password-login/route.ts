import { type NextRequest, NextResponse } from "next/server";

import { rejectCrossSiteAuthPost } from "@/lib/bff/identity-auth";
import { prepareSession, writeSessionCookies } from "@/lib/bff/issue-session";
import { identityPasswordLogin, type LoginFailure, readCredentials } from "@/lib/bff/password-login";
import { rateLimitAnonymous } from "@/lib/bff/rate-limit";

/**
 * Custom UI password login BFF.
 * Calls Identity POST /auth/login server-side, then writes the NextAuth JWT
 * cookie (chunked when the tokens make the JWT larger than one cookie).
 */
export async function POST(req: NextRequest) {
  const secret = process.env.NEXTAUTH_SECRET;
  if (!secret) {
    return NextResponse.json({ ok: false, reason: "unavailable" satisfies LoginFailure }, { status: 503 });
  }

  // Login CSRF: same origin and a JSON body only.
  if (rejectCrossSiteAuthPost(req.method, req.headers)) {
    return NextResponse.json({ ok: false, reason: "invalid_input" satisfies LoginFailure }, { status: 403 });
  }

  // Layer 1: per-IP + global token bucket before any credential check.
  const retry = await rateLimitAnonymous(req.headers);
  if (retry !== null) {
    return NextResponse.json(
      { ok: false, reason: "rate_limited" satisfies LoginFailure },
      { status: 429, headers: { "Retry-After": String(retry) } },
    );
  }

  const creds = await readCredentials(req);
  if (!creds) {
    return NextResponse.json({ ok: false, reason: "invalid_input" satisfies LoginFailure }, { status: 400 });
  }

  const result = await identityPasswordLogin(req.headers, creds.email, creds.password);
  if (!result.ok) {
    return NextResponse.json({ ok: false, reason: result.reason }, { status: result.status });
  }

  const { jwt, me } = await prepareSession(result.tokens, req.headers.get("user-agent"), secret);
  const res = NextResponse.json({
    ok: true,
    onboardingCompleted: Boolean(me?.onboardingCompleted),
  });
  writeSessionCookies(res, jwt, me);
  return res;
}
