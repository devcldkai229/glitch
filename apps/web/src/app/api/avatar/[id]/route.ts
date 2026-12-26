import { requireToken } from "@/lib/bff/session";
import { upstreamJson, UpstreamError } from "@/lib/bff/upstream";

type RouteCtx = { params: Promise<{ id: string }> };

const UUID = /^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$/;

/**
 * GET /api/avatar/{userId}?v=<upload>: an uploaded avatar for <img>. Identity
 * decides whether the viewer may see it and signs a short-lived storage URL;
 * this redirects there. The redirect is cached for less than the URL lives, so
 * a page with many messages asks once. `v` gives a new upload a new URL.
 */
export async function GET(_req: Request, ctx: RouteCtx): Promise<Response> {
  const auth = await requireToken();
  if ("response" in auth) return auth.response;
  const { id } = await ctx.params;
  if (!UUID.test(id)) return new Response(null, { status: 400 });
  try {
    const { url, expires_in } = await upstreamJson<{ url: string; expires_in?: number }>("identity", `/avatars/${id}`, {
      token: auth.token,
      timeoutMs: 5_000,
    });
    const maxAge = Math.max(0, (expires_in ?? 0) - 60);
    return new Response(null, { status: 307, headers: { Location: url, "Cache-Control": `private, max-age=${maxAge}` } });
  } catch (err) {
    const status = err instanceof UpstreamError ? err.status : 502;
    return new Response(null, { status, headers: { "Cache-Control": "private, no-store" } });
  }
}
