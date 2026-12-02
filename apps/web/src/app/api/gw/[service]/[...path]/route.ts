import { getServerSession } from "next-auth";
import { NextResponse } from "next/server";

import { authOptions } from "@/lib/auth";
import {
  boundedQuery,
  FORWARD_REQUEST_HEADERS,
  FORWARD_RESPONSE_HEADERS,
  upstreamTimeout,
  matchGatewayRoute,
  validateParams,
} from "@/lib/bff/gateway-routes";
import { BUCKETS, rateLimit, rateLimitAnonymous } from "@/lib/bff/rate-limit";
import { appOriginFrom, BodyTooLarge, checkSameOrigin, readBoundedBody } from "@/lib/bff/request-guard";
import { upstreamRaw, UpstreamError } from "@/lib/bff/upstream";

/**
 * Generic BFF gateway (GL-ADR-026): same-origin `/api/gw/{service}/{...path}`
 * for Identity, Community, Subscription and Notification.
 * - The Cognito access token comes from the server session; a browser-sent
 *   Authorization header or cookie is never forwarded.
 * - Paths are checked by lib/bff/gateway-routes.ts (no internal routes, no
 *   traversal); the owning service still authorizes every request.
 */

type RouteCtx = { params: Promise<{ service: string; path: string[] }> };

const MAX_BODY_BYTES = 256 * 1024;

function json(status: number, error: string, message: string) {
  return NextResponse.json({ error, message }, { status });
}

async function handle(req: Request, ctx: RouteCtx): Promise<Response> {
  if (checkSameOrigin(req.method, req.headers, appOriginFrom(process.env.NEXTAUTH_URL))) {
    return json(403, "FORBIDDEN", "Cross-origin request refused");
  }
  const { service, path } = await ctx.params;
  const route = matchGatewayRoute(service, req.method, path ?? []);
  if (!route) return json(404, "NOT_FOUND", "Unknown route");
  // Layer 1: malformed ids never reach a cache or a database.
  const bad = validateParams(route.service, path ?? []);
  if (bad) return json(400, "invalid_input", `Malformed ${bad}`);

  const session = await getServerSession(authOptions);
  const token = session?.accessToken;
  if (!token && !route.public) return json(401, "unauthorized", "Sign in required");

  // Layer 1: token bucket per signed-in user, or per IP for anonymous routes.
  const retry = token && session?.userId
    ? await rateLimit(`u:${session.userId}`, BUCKETS.user)
    : await rateLimitAnonymous(req.headers);
  if (retry !== null) {
    return NextResponse.json({ error: "rate_limited", message: "Too many requests" }, { status: 429, headers: { "Retry-After": String(retry) } });
  }

  const query = boundedQuery(new URL(req.url).searchParams);
  if (query === null) return json(400, "invalid_input", "Query too large");

  let body: string | undefined;
  if (req.method !== "GET" && req.method !== "DELETE") {
    try {
      body = await readBoundedBody(req, MAX_BODY_BYTES);
    } catch (err) {
      if (err instanceof BodyTooLarge) return json(413, "invalid_input", "Body too large");
      throw err;
    }
  }
  const headers: Record<string, string> = {};
  for (const h of FORWARD_REQUEST_HEADERS) {
    const v = req.headers.get(h);
    if (v) headers[h] = v;
  }
  // Device list / sign-out-others: Identity needs this device's session hash.
  if (route.service === "identity" && route.servicePath.startsWith("/me/sessions") && session?.sessionHash) {
    headers["X-Glitch-Session-Hash"] = session.sessionHash;
  }

  try {
    const res = await upstreamRaw(route.service, route.servicePath + query, {
      method: req.method,
      token: route.public && !token ? undefined : token,
      headers,
      body,
      timeoutMs: upstreamTimeout(route.service, route.servicePath),
    });
    const out = new Headers();
    for (const h of FORWARD_RESPONSE_HEADERS) {
      const v = res.headers.get(h);
      if (v) out.set(h, v);
    }
    if (!out.has("cache-control")) out.set("cache-control", "no-store");
    out.set("x-content-type-options", "nosniff");
    const empty = res.status === 204 || res.status === 304;
    return new Response(empty ? null : res.text, { status: res.status, headers: out });
  } catch (err) {
    const e = err instanceof UpstreamError ? err : new UpstreamError(502, "upstream_error", "Request failed");
    return json(e.status, e.code, e.message);
  }
}

export const GET = handle;
export const POST = handle;
export const PUT = handle;
export const PATCH = handle;
export const DELETE = handle;
