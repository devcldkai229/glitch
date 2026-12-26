import { getServerSession } from "next-auth";
import { NextResponse } from "next/server";

import { bffAuthOptions } from "@/lib/auth";
import { BUCKETS, rateLimit } from "@/lib/bff/rate-limit";
import { appOriginFrom, checkSameOrigin } from "@/lib/bff/request-guard";
import { serviceUrl } from "@/lib/bff/services";

/** A transparent WebM (48 MB) or an SVGA (16 MB) + meta + multipart overhead; Cosmetics enforces the exact limits. */
const MAX_UPLOAD = 48 * 1024 * 1024 + 256 * 1024;

function json(status: number, error: string, message: string) {
  return NextResponse.json({ error, message }, { status });
}

/**
 * SVGA import for Live gift effects: forwards one multipart upload
 * (svga + meta) to Cosmetics with the session access token. The generic
 * /api/gw proxy is text-only and capped at 256 KB, so binary uploads use this
 * route. Cosmetics checks the designer role and the SVGA structure.
 */
export async function POST(req: Request) {
  if (checkSameOrigin(req.method, req.headers, appOriginFrom(process.env.NEXTAUTH_URL))) {
    return json(403, "FORBIDDEN", "Cross-origin request refused");
  }
  const session = await getServerSession(bffAuthOptions);
  const token = session?.accessToken;
  if (!token || !session?.userId) return json(401, "unauthorized", "Sign in required");
  const retry = await rateLimit(`upload:${session.userId}`, BUCKETS.designerUpload);
  if (retry !== null) {
    return NextResponse.json({ error: "rate_limited", message: "Too many requests" }, { status: 429, headers: { "Retry-After": String(retry) } });
  }
  const type = req.headers.get("content-type") ?? "";
  if (!type.startsWith("multipart/form-data; boundary=")) return json(400, "invalid_input", "Expected a multipart upload");
  const declared = Number(req.headers.get("content-length") ?? "0");
  if (declared > MAX_UPLOAD) return json(413, "invalid_input", "Upload too large");
  const body = await req.arrayBuffer();
  if (body.byteLength > MAX_UPLOAD) return json(413, "invalid_input", "Upload too large");

  let upstream: Response;
  try {
    upstream = await fetch(serviceUrl("cosmetics", "/v1/designer/animations"), {
      method: "POST",
      headers: { Authorization: `Bearer ${token}`, "Content-Type": type },
      body,
      cache: "no-store",
      // A video is transcoded during the call (WebM + stacked MP4 + poster).
      signal: AbortSignal.timeout(180_000),
    });
  } catch {
    return json(502, "upstream_error", "Cosmetics is unreachable");
  }
  const text = await upstream.text();
  return new Response(text, {
    status: upstream.status,
    headers: { "content-type": upstream.headers.get("content-type") ?? "application/json", "cache-control": "no-store" },
  });
}
