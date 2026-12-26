import { clientIp } from "./rate-limit.ts";
import { appOriginFrom, checkSameOrigin } from "./request-guard.ts";

/**
 * Headers for BFF → Identity calls to the public auth routes. Identity counts
 * wrong passwords per client IP; it trusts X-Glitch-Client-IP only together
 * with the internal key, so the browser cannot choose its own bucket.
 * Without IDENTITY_INTERNAL_KEY, Identity falls back to the connection
 * address (the BFF itself: one shared bucket).
 */
export function identityAuthHeaders(incoming: Headers): Record<string, string> {
  const headers: Record<string, string> = {
    "Content-Type": "application/json",
    Accept: "application/json",
  };
  const key = (process.env.IDENTITY_INTERNAL_KEY ?? "").trim();
  const ip = clientIp(incoming);
  if (key && ip !== "direct") {
    headers["X-Glitch-Internal-Key"] = key;
    headers["X-Glitch-Client-IP"] = ip;
  }
  return headers;
}

/**
 * Login CSRF guard for anonymous auth POSTs: same origin only and a JSON
 * body (a cross-site form can send text/plain without a preflight).
 * Returns a reason when the request must be refused.
 */
export function rejectCrossSiteAuthPost(method: string, headers: Headers): string | null {
  const bad = checkSameOrigin(method, headers, appOriginFrom(process.env.NEXTAUTH_URL));
  if (bad) return bad;
  const type = (headers.get("content-type") ?? "").split(";")[0].trim().toLowerCase();
  if (type !== "application/json") return "content-type must be application/json";
  return null;
}
