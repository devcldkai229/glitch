import { getServerSession } from "next-auth";

import { bffAuthOptions } from "@/lib/auth";
import { serviceUrl } from "@/lib/bff/services";

type RouteCtx = { params: Promise<{ id: string; name: string }> };

const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/;
const FILES = new Set(["movie.webm", "alpha.mp4", "poster.png"]);

/**
 * One stored file of a transparent video gift, streamed from Cosmetics (which
 * decides visibility: designers, or anyone once a published gift draws it).
 * Range requests pass through (Safari plays video only with them); content
 * never changes for an id, so the browser keeps it and revalidates by ETag.
 */
export async function GET(req: Request, ctx: RouteCtx) {
  const session = await getServerSession(bffAuthOptions);
  const token = session?.accessToken;
  if (!token) return new Response(null, { status: 401 });
  const { id, name } = await ctx.params;
  if (!UUID.test(id) || !FILES.has(name)) return new Response(null, { status: 404 });
  const headers: Record<string, string> = { Authorization: `Bearer ${token}` };
  for (const h of ["range", "if-none-match", "if-range"]) {
    const v = req.headers.get(h);
    if (v) headers[h] = v;
  }
  let upstream: Response;
  try {
    upstream = await fetch(serviceUrl("cosmetics", `/v1/animations/${id}/file/${name}`), {
      headers,
      cache: "no-store",
      signal: AbortSignal.timeout(30_000),
    });
  } catch {
    return new Response(null, { status: 502 });
  }
  const out = new Headers();
  for (const h of ["content-type", "content-length", "content-range", "accept-ranges", "etag", "cache-control", "last-modified"]) {
    const v = upstream.headers.get(h);
    if (v) out.set(h, v);
  }
  out.set("x-content-type-options", "nosniff");
  if (upstream.status === 304) return new Response(null, { status: 304, headers: out });
  if (upstream.status === 416) return new Response(null, { status: 416, headers: out });
  if (!(upstream.ok || upstream.status === 206) || !upstream.body) return new Response(null, { status: upstream.status === 404 ? 404 : 502 });
  return new Response(upstream.body, { status: upstream.status, headers: out });
}
