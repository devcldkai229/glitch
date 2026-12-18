import { encodeMobileSession, noStoreJson, readMobileSession, refreshMobileToken, sessionBody } from "@/lib/bff/mobile-session-server";
import { BUCKETS, rateLimit, rateLimitAnonymous } from "@/lib/bff/rate-limit";

/**
 * Renews the mobile session (contracts/mobile-session.md). The app calls it
 * about 6 minutes before `expires_at` or after a 401, one call at a time.
 * Identity accepts a concurrent reuse of the refresh token within 30 s, so a
 * retry after a dropped response does not end the session.
 */
export async function POST(req: Request) {
  const current = await readMobileSession(req);
  if (!current) {
    const retry = await rateLimitAnonymous(req.headers);
    if (retry !== null) return noStoreJson({ ok: false, reason: "rate_limited" }, 429, { "Retry-After": String(retry) });
    return noStoreJson({ ok: false, reason: "signed_out" }, 401);
  }

  const userKey = typeof current.token.userId === "string" ? `u:${current.token.userId}` : `s:${current.token.sub ?? "x"}`;
  const retry = await rateLimit(userKey, BUCKETS.user);
  if (retry !== null) return noStoreJson({ ok: false, reason: "rate_limited" }, 429, { "Retry-After": String(retry) });

  const outcome = await refreshMobileToken(current.token);
  if (outcome.kind === "retry") return noStoreJson({ ok: false, reason: "retry" }, 503, { "Retry-After": "5" });
  if (outcome.kind === "signed_out") return noStoreJson({ ok: false, reason: "signed_out" }, 401);

  const session = await encodeMobileSession(outcome.token);
  return noStoreJson(sessionBody(session, outcome.token));
}
