import { encode } from "next-auth/jwt";
import { type NextRequest, NextResponse } from "next/server";

import { rateLimitAnonymous } from "@/lib/bff/rate-limit";
import { isTimeZone, LOCALE_COOKIE, LOCALE_COOKIE_MAX_AGE, normalizeLocale, TZ_COOKIE } from "@/i18n/config";
import { fetchMeSnapshot } from "@/lib/cognito-token";
import { deviceLabel, newSessionId, sessionHash } from "@/lib/session-device";
import { identityUrl } from "@/lib/identity-url";
import {
  chunkSessionToken,
  sessionCookieName,
  sessionCookieNamesToClear,
  type SessionCookieOptions,
} from "@/lib/nextauth-cookie";

type LoginBody = { email?: string; password?: string };

type FailureReason =
  | "invalid_credentials"
  | "unconfirmed"
  | "rate_limited"
  | "unavailable"
  | "invalid_input";

const SESSION_MAX_AGE = 30 * 24 * 60 * 60;

/**
 * Custom UI password login BFF.
 * Calls Identity POST /auth/login server-side, then writes NextAuth JWT cookie
 * (chunked when Cognito tokens make the JWT larger than one cookie).
 */
export async function POST(req: NextRequest) {
  const secret = process.env.NEXTAUTH_SECRET;
  if (!secret) {
    return NextResponse.json(
      { ok: false, reason: "unavailable" satisfies FailureReason },
      { status: 503 },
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
      headers: {
        "Content-Type": "application/json",
        Accept: "application/json",
      },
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

  const expiresIn = payload.expires_in ?? 3600;
  const me = await fetchMeSnapshot(payload.access_token);
  // One app session per sign-in; Identity keeps only its hash (devices list, revoke).
  const sid = newSessionId();
  try {
    await fetch(identityUrl("/me/sessions"), {
      method: "POST",
      headers: {
        Authorization: `Bearer ${payload.access_token}`,
        "Content-Type": "application/json",
        "X-Glitch-Session-Hash": sessionHash(sid),
      },
      body: JSON.stringify({ device_label: deviceLabel(req.headers.get("user-agent")) }),
      signal: AbortSignal.timeout(5_000),
    });
  } catch {
    // Best effort: the sign-in still works; the device just won't be listed.
  }

  const token = await encode({
    token: {
      sub: email,
      email,
      name: me?.handle ?? email,
      accessToken: payload.access_token,
      refreshToken: payload.refresh_token,
      accessTokenExpires: Date.now() + expiresIn * 1000,
      userId: me?.userId,
      handle: me?.handle,
      onboardingCompleted: me?.onboardingCompleted ?? false,
      profileFetchedAt: Date.now(),
      sid,
      sessionCheckedAt: Date.now(),
    },
    secret,
    maxAge: SESSION_MAX_AGE,
  });

  const res = NextResponse.json({
    ok: true,
    onboardingCompleted: Boolean(me?.onboardingCompleted),
  });

  const secure = process.env.NEXTAUTH_URL?.startsWith("https://") ?? false;
  const cookieOpts: SessionCookieOptions = {
    httpOnly: true,
    sameSite: "lax",
    path: "/",
    secure,
    maxAge: SESSION_MAX_AGE,
  };

  // Drop any previous session / chunks so withAuth does not read a stale half-token.
  for (const name of sessionCookieNamesToClear(secure)) {
    res.cookies.set(name, "", { ...cookieOpts, maxAge: 0 });
  }

  const baseName = sessionCookieName(secure);
  for (const part of chunkSessionToken(baseName, token)) {
    res.cookies.set(part.name, part.value, cookieOpts);
  }

  // The account's saved language wins over the browser default.
  if (me?.locale) {
    res.cookies.set(LOCALE_COOKIE, normalizeLocale(me.locale), {
      path: "/", sameSite: "lax", secure, maxAge: LOCALE_COOKIE_MAX_AGE,
    });
  }
  // Same for the time zone every date and time is shown in.
  const tz = me?.timezone;
  if (isTimeZone(tz)) {
    res.cookies.set(TZ_COOKIE, tz, {
      path: "/", sameSite: "lax", secure, maxAge: LOCALE_COOKIE_MAX_AGE,
    });
  }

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
