import { rejectCrossSiteAuthPost } from "@/lib/bff/identity-auth";
import { decodeMobileSession, noStoreJson, redeemMobileCode, sessionBody } from "@/lib/bff/mobile-session-server";
import { isLoginCode, isVerifier } from "@/lib/bff/oauth-binding";
import { readSmallJson } from "@/lib/bff/password-login";
import { rateLimitAnonymous } from "@/lib/bff/rate-limit";

/**
 * Turns the one-time code from `glitch://auth?code=…` (Google sign-in in the
 * system browser) into the mobile session. A code works once, for 60 s,
 * and only with the verifier whose challenge started the flow.
 */
export async function POST(req: Request) {
  if (rejectCrossSiteAuthPost(req.method, req.headers)) return noStoreJson({ ok: false, reason: "invalid_input" }, 403);

  const retry = await rateLimitAnonymous(req.headers);
  if (retry !== null) return noStoreJson({ ok: false, reason: "rate_limited" }, 429, { "Retry-After": String(retry) });

  const body = await readSmallJson<{ code: unknown; verifier: unknown }>(req);
  const { code, verifier } = body ?? {};
  if (typeof code !== "string" || !isLoginCode(code) || !isVerifier(verifier)) {
    return noStoreJson({ ok: false, reason: "invalid_input" }, 400);
  }

  const session = await redeemMobileCode(code, verifier);
  if (session === "unavailable") return noStoreJson({ ok: false, reason: "unavailable" }, 503);
  if (!session) return noStoreJson({ ok: false, reason: "oauth_failed" }, 401);

  const token = await decodeMobileSession(session);
  if (!token) return noStoreJson({ ok: false, reason: "oauth_failed" }, 401);
  return noStoreJson(sessionBody(session, token));
}
