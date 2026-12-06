import { getServerSession } from "next-auth";
import { type NextRequest, NextResponse } from "next/server";

import { bffAuthOptions } from "@/lib/auth";
import { appOriginFrom, checkSameOrigin } from "@/lib/bff/request-guard";
import { upstreamJson } from "@/lib/bff/upstream";
import { isLocale, isTimeZone, LOCALE_COOKIE, LOCALE_COOKIE_MAX_AGE, TZ_COOKIE } from "@/i18n/config";

/**
 * POST /api/locale {locale?, timezone?, save?} — switches the display
 * language and/or time zone. Signed-in users get them saved on their account
 * (Identity PATCH /me, the source of truth restored at every sign-in) unless
 * `save` is false (the caller already saved them). The cookies make the next
 * render use them.
 */
export async function POST(req: NextRequest): Promise<Response> {
  const bad = checkSameOrigin(req.method, req.headers, appOriginFrom(process.env.NEXTAUTH_URL));
  if (bad) return NextResponse.json({ error: "FORBIDDEN", message: bad }, { status: 403 });
  let body: { locale?: unknown; timezone?: unknown; save?: unknown } = {};
  try {
    body = (await req.json()) as typeof body;
  } catch {
    body = {};
  }
  const locale = body.locale === undefined ? undefined : body.locale;
  const timezone = body.timezone === undefined ? undefined : body.timezone;
  if (locale === undefined && timezone === undefined) {
    return NextResponse.json({ error: "invalid_input", message: "locale or timezone required" }, { status: 400 });
  }
  if (locale !== undefined && !isLocale(locale)) {
    return NextResponse.json({ error: "invalid_input", message: "unsupported locale" }, { status: 400 });
  }
  if (timezone !== undefined && !isTimeZone(timezone)) {
    return NextResponse.json({ error: "invalid_input", message: "unsupported time zone" }, { status: 400 });
  }

  let saved = false;
  if (body.save !== false) {
    const token = (await getServerSession(bffAuthOptions))?.accessToken;
    if (token) {
      const patch: Record<string, string> = {};
      if (locale !== undefined) patch.locale = locale;
      if (timezone !== undefined) patch.timezone = timezone;
      try {
        await upstreamJson("identity", "/me", { method: "PATCH", token, body: patch, timeoutMs: 5_000 });
        saved = true;
      } catch {
        return NextResponse.json({ error: "unavailable", message: "could not save the preference" }, { status: 503 });
      }
    }
  }
  const res = NextResponse.json({ locale, timezone, saved }, { headers: { "Cache-Control": "no-store" } });
  // Not secrets; readable keeps client checks simple.
  const opts = { path: "/", maxAge: LOCALE_COOKIE_MAX_AGE, sameSite: "lax" as const, httpOnly: false,
    secure: process.env.NODE_ENV === "production" };
  if (locale !== undefined) res.cookies.set(LOCALE_COOKIE, locale, opts);
  if (timezone !== undefined) res.cookies.set(TZ_COOKIE, timezone, opts);
  return res;
}
