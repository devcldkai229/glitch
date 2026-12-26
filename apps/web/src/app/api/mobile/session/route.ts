import { type NextRequest } from "next/server";

import { rejectCrossSiteAuthPost } from "@/lib/bff/identity-auth";
import { prepareSession } from "@/lib/bff/issue-session";
import { decodeMobileSession, noStoreJson, sessionBody } from "@/lib/bff/mobile-session-server";
import { identityPasswordLogin, type LoginFailure, readCredentials } from "@/lib/bff/password-login";
import { rateLimitAnonymous } from "@/lib/bff/rate-limit";

/**
 * Mobile password sign-in (GL-ADR-069, contracts/mobile-session.md).
 * Same checks as the web login, but the session comes back in the JSON body
 * for the app's secure storage instead of a cookie. The device is registered
 * as an app session at Identity (listed, revocable from another device).
 */
export async function POST(req: NextRequest) {
  const secret = process.env.NEXTAUTH_SECRET;
  if (!secret) return noStoreJson({ ok: false, reason: "unavailable" satisfies LoginFailure }, 503);

  // JSON only; a browser cross-site form cannot read the response anyway.
  if (rejectCrossSiteAuthPost(req.method, req.headers)) {
    return noStoreJson({ ok: false, reason: "invalid_input" satisfies LoginFailure }, 403);
  }

  const retry = await rateLimitAnonymous(req.headers);
  if (retry !== null) {
    return noStoreJson({ ok: false, reason: "rate_limited" satisfies LoginFailure }, 429, { "Retry-After": String(retry) });
  }

  const creds = await readCredentials(req);
  if (!creds) return noStoreJson({ ok: false, reason: "invalid_input" satisfies LoginFailure }, 400);

  const result = await identityPasswordLogin(req.headers, creds.email, creds.password);
  if (!result.ok) return noStoreJson({ ok: false, reason: result.reason }, result.status);

  const { jwt } = await prepareSession(result.tokens, req.headers.get("user-agent"), secret);
  const token = await decodeMobileSession(jwt);
  if (!token) return noStoreJson({ ok: false, reason: "unavailable" satisfies LoginFailure }, 503);
  return noStoreJson(sessionBody(jwt, token));
}
