import { getServerSession } from "next-auth";
import { NextResponse } from "next/server";

import { IdentityApiError } from "@/lib/api/errors";
import { resolveBatchProfiles } from "@/lib/api/identity-internal";
import { messagingFetch } from "@/lib/api/messaging-server";
import { bffAuthOptions } from "@/lib/auth";
import { appOriginFrom, BodyTooLarge, checkSameOrigin, readBoundedBody } from "@/lib/bff/request-guard";
import {
  collectProfileIds,
  filterQuery,
  matchMessagingRoute,
} from "@/lib/messaging/bff-routes";

/**
 * Messaging BFF (GL-ADR-026): an allowlisted proxy to services/messaging.
 * - The access token comes from the server session only; the browser never sends one.
 * - Only routes in lib/messaging/bff-routes.ts pass; anything else is 404.
 * - Responses carrying users get `profiles` from Identity resolve-batch (one call
 *   per response; soft-fails to {} so chat still renders).
 * Messaging stays the authority for permissions; this layer only shapes data.
 */

type RouteCtx = { params: Promise<{ path: string[] }> };

const MAX_BODY_BYTES = 64 * 1024;

async function handle(req: Request, ctx: RouteCtx): Promise<Response> {
  if (checkSameOrigin(req.method, req.headers, appOriginFrom(process.env.NEXTAUTH_URL))) {
    return NextResponse.json({ error: "FORBIDDEN", message: "Cross-origin request refused" }, { status: 403 });
  }
  const session = await getServerSession(bffAuthOptions);
  const token = session?.accessToken;
  if (!token) {
    return NextResponse.json({ error: "unauthorized", message: "Sign in required" }, { status: 401 });
  }

  const { path } = await ctx.params;
  const route = matchMessagingRoute(req.method, path ?? []);
  if (!route) {
    return NextResponse.json({ error: "NOT_FOUND", message: "Unknown messaging route" }, { status: 404 });
  }

  let body: string | undefined;
  if (req.method !== "GET" && req.method !== "DELETE") {
    try {
      body = await readBoundedBody(req, MAX_BODY_BYTES);
    } catch (err) {
      if (err instanceof BodyTooLarge) {
        return NextResponse.json({ error: "invalid_input", message: "Body too large" }, { status: 413 });
      }
      throw err;
    }
  }

  const query = filterQuery(new URL(req.url).searchParams);
  let upstream;
  try {
    upstream = await messagingFetch(token, route.servicePath + query, {
      method: req.method,
      headers: req.headers,
      body,
    });
  } catch (err) {
    const e = err instanceof IdentityApiError ? err : null;
    return NextResponse.json(
      { error: e?.code ?? "upstream_error", message: e?.message ?? "Messaging request failed" },
      { status: e?.status && e.status >= 400 ? e.status : 502 },
    );
  }

  if (upstream.status === 204 || upstream.body === null) {
    return new Response(null, { status: 204 });
  }
  const ids = collectProfileIds(route.shape, upstream.body);
  if (route.shape === "none" || typeof upstream.body !== "object") {
    return NextResponse.json(upstream.body, { status: upstream.status });
  }
  const profiles = ids.length > 0 ? await resolveBatchProfiles(ids) : {};
  return NextResponse.json({ ...(upstream.body as Record<string, unknown>), profiles }, { status: upstream.status });
}

export const GET = handle;
export const POST = handle;
export const PUT = handle;
export const PATCH = handle;
export const DELETE = handle;
