import { privateJson, requireToken } from "@/lib/bff/session";
import { buildShell } from "@/lib/bff/shell-shape";
import { part, upstreamJson } from "@/lib/bff/upstream";

/**
 * GET /api/bff/shell — everything the app shell needs in one request:
 * profile, my communities with mention badges, unread notification count and
 * plan. Five independent upstream calls run in parallel, each with its own
 * timeout; a failed part degrades to null (see `errors`), never a blank page.
 */
export async function GET(): Promise<Response> {
  const auth = await requireToken();
  if ("response" in auth) return auth.response;
  const { token } = auth;
  const t = { token, timeoutMs: 5_000 };

  const [me, communities, unread, badges, billing] = await Promise.all([
    part(upstreamJson("identity", "/me", t)),
    part(upstreamJson("community", "/v1/me/communities", t)),
    part(upstreamJson("notification", "/v1/notifications/unread-count", t)),
    part(upstreamJson("notification", "/v1/notifications/badges", { ...t, method: "POST", body: {} })),
    part(upstreamJson("subscription", "/v1/me/billing", t)),
  ]);
  if (!me.ok && me.status === 401) {
    return privateJson({ error: "unauthorized", message: "Sign in required" }, 401);
  }
  return privateJson(buildShell({ me, communities, unread, badges, billing }));
}
