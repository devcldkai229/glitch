import { getServerSession } from "next-auth";

import { bffAuthOptions } from "@/lib/auth";
import { communityUrl } from "@/lib/community-url";

type RouteCtx = { params: Promise<{ id: string; kind: string }> };

const UUID = /^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$/;
const VERSION = /^[0-9a-f]{1,32}$/;

/**
 * Community icon/banner bytes for <img> (GL-ADR-033), streamed from Community
 * (which reads S3 and decides access: public communities for everyone,
 * private ones for active members). `?v=` is the object-key hash, so a public
 * image is cached immutably and a new upload gets a new URL.
 */
export async function GET(req: Request, ctx: RouteCtx) {
  const session = await getServerSession(bffAuthOptions);
  const token = session?.accessToken;
  if (!token) return new Response(null, { status: 401 });
  const { id, kind } = await ctx.params;
  if (!UUID.test(id) || (kind !== "icon" && kind !== "banner")) return new Response(null, { status: 400 });
  const v = new URL(req.url).searchParams.get("v") ?? "";
  if (v && !VERSION.test(v)) return new Response(null, { status: 400 });

  const headers: Record<string, string> = { Authorization: `Bearer ${token}` };
  const inm = req.headers.get("if-none-match");
  if (inm) headers["If-None-Match"] = inm;
  let upstream: Response;
  try {
    upstream = await fetch(communityUrl(`/v1/communities/${id}/assets/${kind}${v ? `?v=${v}` : ""}`), {
      headers,
      cache: "no-store",
      signal: AbortSignal.timeout(15_000),
    });
  } catch {
    return new Response(null, { status: 502 });
  }
  const out = new Headers();
  for (const h of ["content-type", "content-length", "etag", "cache-control", "x-content-type-options"]) {
    const val = upstream.headers.get(h);
    if (val) out.set(h, val);
  }
  if (upstream.status === 304) return new Response(null, { status: 304, headers: out });
  if (!upstream.ok || !upstream.body) return new Response(null, { status: upstream.status === 404 ? 404 : 502 });
  return new Response(upstream.body, { status: 200, headers: out });
}
