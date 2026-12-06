import { type NextRequest, NextResponse } from "next/server";

import { identityAuthHeaders, rejectCrossSiteAuthPost } from "@/lib/bff/identity-auth";
import { rateLimitAnonymous } from "@/lib/bff/rate-limit";
import { prepareSession, writeSessionCookies } from "@/lib/bff/issue-session";
import { identityUrl } from "@/lib/identity-url";

type LoginBody = { email?: string; password?: string };

type FailureReason =
  | "invalid_credentials"
  | "unconfirmed"
  | "rate_limited"
  | "unavailable"
  | "invalid_input";

/**
 * Custom UI password login BFF.
 * Calls Identity POST /auth/login server-side, then writes the NextAuth JWT
 * cookie (chunked when the tokens make the JWT larger than one cookie).
 */
export async function POST(req: NextRequest) {
  const secret = process.env.NEXTAUTH_SECRET;
  if (!secret) {
    return NextResponse.json(
      { ok: false, reason: "unavailable" satisfies FailureReason },
      { status: 503 },
    );
  }

  // Login CSRF: same origin and a JSON body only.
  if (rejectCrossSiteAuthPost(req.method, req.headers)) {
    return NextResponse.json(
      { ok: false, reason: "invalid_input" satisfies FailureReason },
      { status: 403 },
    );
  }

  // Layer 1: per-IP + global token bucket before any credential check.
  const retry = await rateLimitAnonymous(req.headers);
  if (retry !== null) {
    return NextResponse.json(
      { ok: false, reason: "rate_limited" satisfies FailureReason },
      { status: 429, headers: { "Retry-After": String(retry) } },
    );
  }

  let body: LoginBody;
  try {
    body = (await req.json()) as LoginBody;
  } catch {
    return NextResponse.json(
      { ok: false, reason: "invalid_input" satisfies FailureReason },
      { status: 400 },
    );
  }

  const email = (body.email ?? "").trim().toLowerCase();
  const password = body.password ?? "";
  if (!email || !password) {
    return NextResponse.json(
      { ok: false, reason: "invalid_input" satisfies FailureReason },
      { status: 400 },
    );
  }

  let idRes: Response;
  try {
    idRes = await fetch(identityUrl("/auth/login"), {
      method: "POST",
      headers: identityAuthHeaders(req.headers),
      body: JSON.stringify({ email, password }),
      signal: AbortSignal.timeout(15_000),
    });
  } catch {
    return NextResponse.json(
      { ok: false, reason: "unavailable" satisfies FailureReason },
      { status: 503 },
    );
  }

  let payload: {
    error?: string;
    access_token?: string;
    refresh_token?: string;
    expires_in?: number;
  } = {};
  try {
    payload = (await idRes.json()) as typeof payload;
  } catch {
    /* ignore */
  }

  if (!idRes.ok) {
    const reason = mapIdentityError(idRes.status, payload.error);
    const status =
      reason === "unconfirmed"
        ? 403
        : reason === "rate_limited"
          ? 429
          : reason === "unavailable"
            ? 503
            : reason === "invalid_input"
              ? 400
              : 401;
    return NextResponse.json({ ok: false, reason }, { status });
  }

  if (!payload.access_token || !payload.refresh_token) {
    return NextResponse.json(
      { ok: false, reason: "unavailable" satisfies FailureReason },
      { status: 503 },
    );
  }

  const { jwt, me } = await prepareSession(
    { access_token: payload.access_token, refresh_token: payload.refresh_token, expires_in: payload.expires_in },
    req.headers.get("user-agent"),
    secret,
  );
  const res = NextResponse.json({
    ok: true,
    onboardingCompleted: Boolean(me?.onboardingCompleted),
  });
  writeSessionCookies(res, jwt, me);
  return res;
}

function mapIdentityError(
  status: number,
  code: string | undefined,
): FailureReason {
  if (code === "unconfirmed" || status === 403) return "unconfirmed";
  if (code === "rate_limited" || status === 429) return "rate_limited";
  if (code === "unavailable" || status === 503) return "unavailable";
  if (code === "invalid_input" || status === 400) return "invalid_input";
  return "invalid_credentials";
}
