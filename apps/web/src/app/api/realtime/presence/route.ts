import { appOriginFrom, checkSameOrigin } from "@/lib/bff/request-guard";
import { privateJson, requireToken } from "@/lib/bff/session";
import { upstreamJson, UpstreamError } from "@/lib/bff/upstream";

const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

/**
 * POST /api/realtime/presence {user_ids ≤ 100} — who is online (Realtime
 * connection counters). Coarse by design: online somewhere, no location.
 */
export async function POST(req: Request): Promise<Response> {
  if (checkSameOrigin("POST", req.headers, appOriginFrom(process.env.NEXTAUTH_URL))) {
    return privateJson({ error: "FORBIDDEN", message: "Cross-origin request refused" }, 403);
  }
  const auth = await requireToken();
  if ("response" in auth) return auth.response;
  let ids: unknown;
  try {
    ids = ((await req.json()) as { user_ids?: unknown }).user_ids;
  } catch {
    ids = undefined;
  }
  if (!Array.isArray(ids) || ids.length === 0 || ids.length > 100 || !ids.every((x) => typeof x === "string" && UUID.test(x))) {
    return privateJson({ error: "invalid_input", message: "user_ids: 1..100 UUIDs" }, 400);
  }
  try {
    const out = await upstreamJson<{ items: Array<{ user_id: string; online: boolean | null }> }>("realtime", "/v1/presence/query", {
      method: "POST",
      token: auth.token,
      body: { user_ids: ids },
      timeoutMs: 3_000,
    });
    return privateJson(out);
  } catch (err) {
    const e = err instanceof UpstreamError ? err : new UpstreamError(502, "upstream_error", "Realtime unavailable");
    return privateJson({ error: e.code, message: "Presence unavailable" }, e.status >= 400 ? e.status : 502);
  }
}
