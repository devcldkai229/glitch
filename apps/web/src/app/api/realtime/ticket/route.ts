import { appOriginFrom, checkSameOrigin } from "@/lib/bff/request-guard";
import { privateJson, requireToken } from "@/lib/bff/session";
import { upstreamJson, UpstreamError } from "@/lib/bff/upstream";

/**
 * POST /api/realtime/ticket — exchanges the server session's access token for
 * a single-use, 30-second Realtime ticket (realtime-api-plan RT1). The browser
 * opens `GET /ws?ticket=…` with it and never sees the access token.
 */
export async function POST(req: Request): Promise<Response> {
  if (checkSameOrigin("POST", req.headers, appOriginFrom(process.env.NEXTAUTH_URL))) {
    return privateJson({ error: "FORBIDDEN", message: "Cross-origin request refused" }, 403);
  }
  const auth = await requireToken();
  if ("response" in auth) return auth.response;
  try {
    const out = await upstreamJson<{ ticket: string; ws_url?: string; expires_at?: string }>("realtime", "/v1/tickets", {
      method: "POST",
      token: auth.token,
      timeoutMs: 5_000,
    });
    return privateJson({ ticket: out.ticket, wsUrl: out.ws_url ?? null, expiresAt: out.expires_at ?? null });
  } catch (err) {
    const e = err instanceof UpstreamError ? err : new UpstreamError(502, "upstream_error", "Realtime unavailable");
    return privateJson({ error: e.code, message: "Realtime unavailable" }, e.status >= 400 ? e.status : 502);
  }
}
