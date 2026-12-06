import { encode } from "next-auth/jwt";
import type { NextResponse } from "next/server";

import { isTimeZone, LOCALE_COOKIE, LOCALE_COOKIE_MAX_AGE, normalizeLocale, TZ_COOKIE } from "@/i18n/config";
import { fetchMeSnapshot, type MeSnapshot } from "@/lib/auth-token";
import { identityUrl } from "@/lib/identity-url";
import {
  chunkSessionToken,
  sessionCookieName,
  sessionCookieNamesToClear,
  type SessionCookieOptions,
} from "@/lib/nextauth-cookie";
import { deviceLabel, newSessionId, sessionHash } from "@/lib/session-device";

export const SESSION_MAX_AGE = 30 * 24 * 60 * 60;

export type IdentityTokens = {
  access_token: string;
  refresh_token: string;
  expires_in?: number;
};

export function secureCookies(): boolean {
  return process.env.NEXTAUTH_URL?.startsWith("https://") ?? false;
}

/**
 * Turns tokens from Identity (password login or Google exchange) into the
 * NextAuth session: reads /me, registers this device as an app session
 * (Identity keeps only its hash) and encodes the JWT cookie. The refresh
 * token stays inside the HttpOnly cookie.
 */
export async function prepareSession(
  tokens: IdentityTokens,
  userAgent: string | null,
  secret: string,
): Promise<{ jwt: string; me: MeSnapshot | null }> {
  const sid = newSessionId();
  const [me] = await Promise.all([
    fetchMeSnapshot(tokens.access_token).catch(() => null),
    fetch(identityUrl("/me/sessions"), {
      method: "POST",
      headers: {
        Authorization: `Bearer ${tokens.access_token}`,
        "Content-Type": "application/json",
        "X-Glitch-Session-Hash": sessionHash(sid),
      },
      body: JSON.stringify({ device_label: deviceLabel(userAgent) }),
      signal: AbortSignal.timeout(5_000),
    }).catch(() => {
      // Best effort: the sign-in still works; the device just won't be listed.
    }),
  ]);

  const subject = me?.userId ?? "pending";
  const jwt = await encode({
    token: {
      sub: subject,
      name: me?.handle,
      accessToken: tokens.access_token,
      refreshToken: tokens.refresh_token,
      accessTokenExpires: Date.now() + (tokens.expires_in ?? 900) * 1000,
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
  return { jwt, me };
}

/** Writes the session cookie (chunked when large), the saved locale and time zone. */
export function writeSessionCookies(res: NextResponse, jwt: string, me: MeSnapshot | null) {
  const secure = secureCookies();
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
  for (const part of chunkSessionToken(sessionCookieName(secure), jwt)) {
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
}
