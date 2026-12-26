import { getServerSession } from "next-auth";

import { bffAuthOptions } from "@/lib/auth";
import { serviceUrl } from "@/lib/bff/services";

type RouteCtx = { params: Promise<{ id: string; file: string }> };

const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/;
const FILES = new Set(["sheet.json", "sheet.png"]);

/**
 * Designer Studio asset files (GL-ADR-035) for the sprite renderer: the frame
 * manifest and the PNG, streamed from Cosmetics (which reads LocalStack S3 and
 * decides visibility: designers, or anyone once a published item uses it).
 * Content never changes for an id, so the browser keeps it and revalidates by ETag.
 */
export async function GET(req: Request, ctx: RouteCtx) {
  const session = await getServerSession(bffAuthOptions);
  const token = session?.accessToken;
  if (!token) return new Response(null, { status: 401 });
  const { id, file } = await ctx.params;
  if (!UUID.test(id) || !FILES.has(file)) return new Response(null, { status: 404 });

  const headers: Record<string, string> = { Authorization: `Bearer ${token}` };
  const inm = req.headers.get("if-none-match");
  if (inm) headers["If-None-Match"] = inm;
  let upstream: Response;
  try {
    upstream = await fetch(serviceUrl("cosmetics", `/v1/assets/${id}/${file}`), {
      headers,
      cache: "no-store",
      signal: AbortSignal.timeout(15_000),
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
  if (!upstream.ok || !upstream.body) return new Response(null, { status: upstream.status === 404 ? 404 : 502 });
  return new Response(upstream.body, { status: 200, headers: out });
}
