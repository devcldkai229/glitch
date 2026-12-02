import { getServerSession } from "next-auth";

import { authOptions } from "@/lib/auth";
import { messagingUrl } from "@/lib/messaging-url";

type RouteCtx = { params: Promise<{ id: string }> };

const UUID = /^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$/;

/**
 * Sticker bytes for <img>: streamed from Messaging (which reads S3). Object
 * keys are content hashes, so the response is cached for a year and revalidated
 * by ETag; the browser downloads each sticker once. `?v=thumb` is the static
 * 160px preview used by the picker grid.
 */
export async function GET(req: Request, ctx: RouteCtx) {
  const session = await getServerSession(authOptions);
  const token = session?.accessToken;
  if (!token) return new Response(null, { status: 401 });
  const { id } = await ctx.params;
  if (!UUID.test(id)) return new Response(null, { status: 400 });
  const variant = new URL(req.url).searchParams.get("v") === "thumb" ? "thumb" : "full";

  const headers: Record<string, string> = { Authorization: `Bearer ${token}` };
  const inm = req.headers.get("if-none-match");
  if (inm) headers["If-None-Match"] = inm;
  let upstream: Response;
  try {
    upstream = await fetch(messagingUrl(`/v1/stickers/${id}/file?variant=${variant}`), {
      headers,
      cache: "no-store",
      signal: AbortSignal.timeout(15_000),
    });
  } catch {
    return new Response(null, { status: 502 });
  }
  const out = new Headers();
  for (const h of ["content-type", "content-length", "etag", "cache-control", "x-content-type-options"]) {
    const v = upstream.headers.get(h);
    if (v) out.set(h, v);
  }
  if (upstream.status === 304) return new Response(null, { status: 304, headers: out });
  if (!upstream.ok || !upstream.body) return new Response(null, { status: upstream.status === 404 ? 404 : 502 });
  return new Response(upstream.body, { status: 200, headers: out });
}
