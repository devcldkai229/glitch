import { resolveBatchProfiles } from "@/lib/api/identity-internal";
import { privateJson, requireToken } from "@/lib/bff/session";
import { upstreamJson, UpstreamError } from "@/lib/bff/upstream";

/**
 * GET /api/bff/notifications?filter=all|unread&cursor=&limit=
 * One inbox page plus the actors' profiles (one Identity resolve-batch per
 * page; Identity failing only loses names, the list still renders).
 */
export async function GET(req: Request): Promise<Response> {
  const auth = await requireToken();
  if ("response" in auth) return auth.response;
  const q = new URL(req.url).searchParams;
  const up = new URLSearchParams();
  const filter = q.get("filter") === "unread" ? "unread" : "all";
  up.set("filter", filter);
  const cursor = q.get("cursor");
  if (cursor && cursor.length <= 200) up.set("cursor", cursor);
  const limit = Math.min(50, Math.max(1, Number(q.get("limit")) || 20));
  up.set("limit", String(limit));

  type Page = { items: Array<{ actor_user_id?: string | null }>; next_cursor: string | null };
  let page: Page;
  try {
    page = await upstreamJson<Page>("notification", `/v1/notifications?${up}`, { token: auth.token, timeoutMs: 6_000 });
  } catch (err) {
    const e = err instanceof UpstreamError ? err : new UpstreamError(502, "upstream_error", "Notifications unavailable");
    return privateJson({ error: e.code, message: "Notifications unavailable" }, e.status >= 400 ? e.status : 502);
  }
  const actorIds = page.items.map((i) => i.actor_user_id).filter((v): v is string => Boolean(v));
  const profiles = actorIds.length > 0 ? await resolveBatchProfiles(actorIds, { timeoutMs: 3_000 }) : {};
  return privateJson({ ...page, profiles });
}
