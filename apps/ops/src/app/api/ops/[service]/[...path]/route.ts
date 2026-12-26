import type { NextRequest } from "next/server";

import { asOperator } from "@/server/forward";
import { opsUrl, sameOrigin } from "@/server/paths";
import { fail } from "@/server/session";

type Ctx = { params: Promise<{ service: string; path: string[] }> };

/** The only request headers a browser may pass on; the operator's identity is never one of them. */
const FORWARD = ["x-glitch-ops-reason", "x-glitch-ops-note", "x-glitch-case-id", "x-glitch-approval-id", "idempotency-key", "if-match"];

async function handle(req: NextRequest, ctx: Ctx) {
  const { service, path } = await ctx.params;
  const url = opsUrl(service, path, req.nextUrl.search);
  if (!url) return fail(404, "not_found");
  if (req.method === "GET") return asOperator(url, { method: "GET" });
  if (!sameOrigin(req.headers)) return fail(403, "bad_origin");
  const body = await req.text();
  if (body.length > 64 * 1024) return fail(413, "too_large");
  const headers: Record<string, string> = { "Content-Type": "application/json" };
  for (const name of FORWARD) {
    const v = req.headers.get(name);
    if (v) headers[name] = v;
  }
  return asOperator(url, { method: req.method, body: req.method === "DELETE" ? undefined : body || "{}" }, headers);
}

export { handle as DELETE, handle as GET, handle as POST };
