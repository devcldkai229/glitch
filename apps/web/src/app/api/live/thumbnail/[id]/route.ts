import { getServerSession } from "next-auth";

import { bffAuthOptions } from "@/lib/auth";
import { serviceUrl } from "@/lib/bff/services";

type RouteCtx = { params: Promise<{ id: string }> };

const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

/**
 * Live Discovery thumbnail (GL-ADR-044): the latest JPEG Broadcast grabbed
 * from a live stream, streamed as bytes. Broadcast decides who may see it
 * (the same rule as watching); cards show it instead of opening a player.
 */
export async function GET(req: Request, ctx: RouteCtx) {
  const session = await getServerSession(bffAuthOptions);
  const token = session?.accessToken;
  if (!token) return new Response(null, { status: 401 });
  const { id } = await ctx.params;
  if (!UUID.test(id)) return new Response(null, { status: 404 });

  const headers: Record<string, string> = { Authorization: `Bearer ${token}` };
  const inm = req.headers.get("if-none-match");
  if (inm) headers["If-None-Match"] = inm;
  let upstream: Response;
  try {
    upstream = await fetch(serviceUrl("broadcast", `/v1/broadcasts/${id}/thumbnail`), {
      headers,
      cache: "no-store",
      signal: AbortSignal.timeout(5_000),
    });
  } catch {
    return new Response(null, { status: 502 });
  }
  const out = new Headers();
  for (const h of ["content-type", "content-length", "etag", "cache-control"]) {
    const v = upstream.headers.get(h);
    if (v) out.set(h, v);
  }
  out.set("x-content-type-options", "nosniff");
  if (upstream.status === 304) return new Response(null, { status: 304, headers: out });
  if (!upstream.ok || !upstream.body || upstream.headers.get("content-type") !== "image/jpeg") {
    return new Response(null, { status: upstream.status === 404 ? 404 : 502 });
  }
  return new Response(upstream.body, { status: 200, headers: out });
}
