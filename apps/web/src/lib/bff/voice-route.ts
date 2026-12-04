import { getServerSession } from "next-auth";

import { resolveBatchProfiles } from "@/lib/api/identity-internal";
import { bffAuthOptions } from "@/lib/auth";
import { BUCKETS, rateLimit } from "@/lib/bff/rate-limit";
import { appOriginFrom, BodyTooLarge, checkSameOrigin, readBoundedBody } from "@/lib/bff/request-guard";
import { privateJson } from "@/lib/bff/session";
import { UpstreamError } from "@/lib/bff/upstream";

/** Shared guard for the voice BFF writes: same origin, session, per-user rate limit, bounded JSON body. */
export async function voiceGuard(req: Request, maxBytes = 8 * 1024): Promise<
  { token: string; userId: string; body: unknown } | { response: Response }
> {
  if (checkSameOrigin(req.method, req.headers, appOriginFrom(process.env.NEXTAUTH_URL))) {
    return { response: privateJson({ error: "FORBIDDEN", message: "Cross-origin request refused" }, 403) };
  }
  const session = await getServerSession(bffAuthOptions);
  const token = session?.accessToken;
  const userId = session?.userId;
  if (!token || !userId) return { response: privateJson({ error: "unauthorized", message: "Sign in required" }, 401) };
  const retry = await rateLimit(`u:${userId}`, BUCKETS.user);
  if (retry !== null) return { response: privateJson({ error: "rate_limited", message: "Too many requests" }, 429) };
  let raw = "";
  try {
    raw = (await readBoundedBody(req, maxBytes)) ?? "";
  } catch (err) {
    if (err instanceof BodyTooLarge) return { response: privateJson({ error: "invalid_input", message: "Body too large" }, 413) };
    throw err;
  }
  let body: unknown = {};
  if (raw) {
    try {
      body = JSON.parse(raw);
    } catch {
      return { response: privateJson({ error: "invalid_input", message: "Invalid JSON" }, 400) };
    }
  }
  return { token, userId, body };
}

export function voiceError(err: unknown): Response {
  const e = err instanceof UpstreamError ? err : new UpstreamError(502, "upstream_error", "Voice unavailable");
  return privateJson({ error: e.code, message: e.message }, e.status >= 400 ? e.status : 502);
}

/** Profiles for every participant in the given rosters (soft-fail to {}). */
export async function rosterProfiles(lists: Array<Array<{ user_id: string }>>, extra: string[] = []) {
  const ids = [...extra, ...lists.flatMap((l) => l.map((p) => p.user_id))];
  return ids.length > 0 ? resolveBatchProfiles(ids, { timeoutMs: 2_500 }) : {};
}
