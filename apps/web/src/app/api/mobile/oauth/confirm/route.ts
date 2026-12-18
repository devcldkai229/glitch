import { type NextRequest, NextResponse } from "next/server";

import { getLocale, getT } from "@/i18n/server";
import { secureCookies } from "@/lib/bff/issue-session";
import { mobileScheme } from "@/lib/bff/mobile-session";
import { endIdentitySession } from "@/lib/bff/end-session";
import {
  decodeMobileSession,
  issueMobileCode,
  OAUTH_PENDING_COOKIE,
  peekPendingSignIn,
  takePendingSignIn,
} from "@/lib/bff/mobile-session-server";
import { appOriginFrom, readBoundedBody } from "@/lib/bff/request-guard";

/**
 * Confirmation step of Google sign-in for the mobile app (security review
 * 2026-12-18): the browser asks "Sign in to the GLITCH app on this device as
 * @handle?" before a code is handed to whatever app owns the custom scheme.
 * GET shows the page (no script, framed by nobody: X-Frame-Options DENY);
 * a same-origin form POST issues the one-time code or cancels.
 */

function escapeHtml(s: string): string {
  return s.replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" })[c] ?? c);
}

function html(body: string, title: string, lang: string, status = 200) {
  const page = `<!doctype html><html lang="${lang}"><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1"><title>${escapeHtml(title)}</title>
<style>
body{margin:0;min-height:100vh;display:grid;place-items:center;background:#0b0b10;color:#f4f4f6;font:16px/1.5 system-ui,sans-serif}
main{max-width:26rem;padding:2rem 1.5rem}h1{font-size:1.35rem;margin:0 0 .75rem}p{color:#b6b6c2;margin:.5rem 0}
.warn{border:1px solid #6b4b16;background:#2a1f0b;color:#f3d9a4;border-radius:.75rem;padding:.75rem 1rem;margin:1rem 0}
form{display:flex;gap:.75rem;margin-top:1.25rem}button{flex:1;border:0;border-radius:.75rem;padding:.85rem;font:inherit;font-weight:600}
.ok{background:#8b5cf6;color:#fff}.no{background:#26262f;color:#f4f4f6}button:focus-visible{outline:2px solid #fff;outline-offset:2px}
</style></head><body><main>${body}</main></body></html>`;
  return new NextResponse(page, {
    status,
    headers: {
      "Content-Type": "text/html; charset=utf-8",
      "Cache-Control": "no-store",
      "Content-Security-Policy": "default-src 'none'; style-src 'unsafe-inline'; form-action 'self'; frame-ancestors 'none'; base-uri 'none'",
    },
  });
}

function clearPending(res: NextResponse) {
  res.cookies.set(OAUTH_PENDING_COOKIE, "", {
    httpOnly: true,
    sameSite: "lax",
    path: "/api/mobile/oauth",
    secure: secureCookies(),
    maxAge: 0,
  });
  return res;
}

export async function GET(req: NextRequest) {
  const t = await getT();
  const lang = await getLocale();
  const id = req.cookies.get(OAUTH_PENDING_COOKIE)?.value ?? "";
  const pending = id ? await peekPendingSignIn(id) : null;
  if (!pending) {
    return clearPending(html(`<h1>${escapeHtml(t("mobileConfirm.pageTitle"))}</h1><p>${escapeHtml(t("mobileConfirm.expired"))}</p>`,
      t("mobileConfirm.pageTitle"), lang, 410));
  }
  const who = pending.handle ? t("mobileConfirm.as", { handle: pending.handle }) : t("mobileConfirm.asUnknown");
  const body = `<h1>${escapeHtml(t("mobileConfirm.heading"))}</h1>
<p>${escapeHtml(who)}</p>
<p class="warn">${escapeHtml(t("mobileConfirm.warning"))}</p>
<form method="post" action="/api/mobile/oauth/confirm">
<button class="no" type="submit" name="action" value="cancel">${escapeHtml(t("mobileConfirm.cancel"))}</button>
<button class="ok" type="submit" name="action" value="confirm">${escapeHtml(t("mobileConfirm.confirm"))}</button>
</form>`;
  return html(body, t("mobileConfirm.pageTitle"), lang);
}

export async function POST(req: NextRequest) {
  const back = (query: string) => clearPending(NextResponse.redirect(new URL(`${mobileScheme()}://auth?${query}`), 303));

  // Only our own page may confirm: a browser form POST always carries Origin.
  const origin = req.headers.get("origin");
  const appOrigin = appOriginFrom(process.env.NEXTAUTH_URL) ?? req.nextUrl.origin;
  if (origin !== appOrigin) return back("error=oauth_failed");

  let action = "";
  try {
    const raw = (await readBoundedBody(req, 256)) ?? "";
    action = new URLSearchParams(raw).get("action") ?? "";
  } catch {
    return back("error=oauth_failed");
  }

  const id = req.cookies.get(OAUTH_PENDING_COOKIE)?.value ?? "";
  const pending = id ? await takePendingSignIn(id) : null;
  if (!pending) return back("error=oauth_failed");
  if (action !== "confirm") {
    // The Identity session made for this sign-in is ended, not left behind.
    await endIdentitySession(await decodeMobileSession(pending.session));
    return back("error=cancelled");
  }

  const code = await issueMobileCode(pending.session, pending.challenge);
  if (!code) return back("error=unavailable");
  return back(`code=${code}`);
}
