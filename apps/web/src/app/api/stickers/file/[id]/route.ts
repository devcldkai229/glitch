import { getServerSession } from "next-auth";

import { bffAuthOptions } from "@/lib/auth";
import { messagingUrl } from "@/lib/messaging-url";

type RouteCtx = { params: Promise<{ id: string }> };

const UUID = /^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$/;

/**
 * Sticker bytes for <img>. With a CDN configured (STICKER_PUBLIC_BASE_URL in
 * Messaging) Messaging answers 308 to the CloudFront URL and this route passes
 * the redirect on, so the bytes never cross the BFF. Otherwise the bytes are
 * streamed from Messaging (which reads S3). Object keys are content hashes, so
 * the bytes are cached for a year and revalidated by ETag. `?v=thumb` is the
 * static 160px preview used by the picker grid.
 */
export async function GET(req: Request, ctx: RouteCtx) {
  const session = await getServerSession(bffAuthOptions);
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
      redirect: "manual",
      signal: AbortSignal.timeout(15_000),
    });
  } catch {
    return new Response(null, { status: 502 });
  }
  if (upstream.status === 308 || upstream.status === 307) {
    const location = upstream.headers.get("location") ?? "";
    // Only absolute http(s) URLs from Messaging; anything else is an upstream fault.
    if (!/^https?:\/\//i.test(location)) return new Response(null, { status: 502 });
    const redirect = new Headers({ location });
    redirect.set("cache-control", upstream.headers.get("cache-control") ?? "private, max-age=86400");
    return new Response(null, { status: upstream.status, headers: redirect });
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
