import { getServerSession } from "next-auth";

import { bffAuthOptions } from "@/lib/auth";
import { serviceUrl } from "@/lib/bff/services";

type RouteCtx = { params: Promise<{ id: string; n: string }> };

const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/;

/**
 * One sound of an SVGA gift (MP3), streamed from Cosmetics with the same
 * visibility as the movie. Immutable for an id.
 */
export async function GET(_req: Request, ctx: RouteCtx) {
  const session = await getServerSession(bffAuthOptions);
  const token = session?.accessToken;
  if (!token) return new Response(null, { status: 401 });
  const { id, n } = await ctx.params;
  if (!UUID.test(id) || !/^[0-7]$/.test(n)) return new Response(null, { status: 404 });
  let upstream: Response;
  try {
    upstream = await fetch(serviceUrl("cosmetics", `/v1/animations/${id}/audio/${n}`), {
      headers: { Authorization: `Bearer ${token}` },
      cache: "no-store",
      signal: AbortSignal.timeout(15_000),
    });
  } catch {
    return new Response(null, { status: 502 });
  }
  if (!upstream.ok || !upstream.body) return new Response(null, { status: upstream.status === 404 ? 404 : 502 });
  const out = new Headers({ "content-type": "audio/mpeg", "x-content-type-options": "nosniff" });
  for (const h of ["content-length", "cache-control"]) {
    const v = upstream.headers.get(h);
    if (v) out.set(h, v);
  }
  return new Response(upstream.body, { status: 200, headers: out });
}
