import { getServerSession } from "next-auth";
import { type NextRequest, NextResponse } from "next/server";

import { bffAuthOptions } from "@/lib/auth";
import { appOriginFrom, checkSameOrigin } from "@/lib/bff/request-guard";
import { upstreamJson } from "@/lib/bff/upstream";
import { isLocale, LOCALE_COOKIE, LOCALE_COOKIE_MAX_AGE } from "@/i18n/config";

/**
 * POST /api/locale {locale} — switches the UI language. Signed-in users get
 * it saved on their account (Identity PATCH /me {locale}, the source of
 * truth restored at every sign-in); the cookie makes the next render use it.
 */
export async function POST(req: NextRequest): Promise<Response> {
  const bad = checkSameOrigin(req.method, req.headers, appOriginFrom(process.env.NEXTAUTH_URL));
  if (bad) return NextResponse.json({ error: "FORBIDDEN", message: bad }, { status: 403 });
  let locale: unknown;
  try {
    locale = ((await req.json()) as { locale?: unknown }).locale;
  } catch {
    locale = undefined;
  }
  if (!isLocale(locale)) {
    return NextResponse.json({ error: "invalid_input", message: "unsupported locale" }, { status: 400 });
  }
  let saved = false;
  const token = (await getServerSession(bffAuthOptions))?.accessToken;
  if (token) {
    try {
      await upstreamJson("identity", "/me", { method: "PATCH", token, body: { locale }, timeoutMs: 5_000 });
      saved = true;
    } catch {
      return NextResponse.json({ error: "unavailable", message: "could not save the language" }, { status: 503 });
    }
  }
  const res = NextResponse.json({ locale, saved }, { headers: { "Cache-Control": "no-store" } });
  res.cookies.set(LOCALE_COOKIE, locale, {
    path: "/",
    maxAge: LOCALE_COOKIE_MAX_AGE,
    sameSite: "lax",
    httpOnly: false, // not a secret; readable keeps client checks simple
    secure: process.env.NODE_ENV === "production",
  });
  return res;
}
