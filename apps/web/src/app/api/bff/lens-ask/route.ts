import { getServerSession } from "next-auth";
import { NextResponse } from "next/server";

import { bffAuthOptions } from "@/lib/auth";
import { BUCKETS, rateLimit } from "@/lib/bff/rate-limit";
import { appOriginFrom, BodyTooLarge, checkSameOrigin, readBoundedBody } from "@/lib/bff/request-guard";
import { serviceUrl } from "@/lib/bff/services";
import { parseAskBody, safeAskId, upstreamFailure } from "@/lib/lens/bff";

/**
 * Lens Quick Ask (AI-9) SSE proxy: POST /api/bff/lens-ask {channel_id, question}
 * → Lens POST /v1/channels/{channel_id}/lens/ask. The generic gateway buffers
 * responses; this route passes the event stream through chunk by chunk. The
 * client aborting aborts the upstream request, which stops generation.
 * Lens decides who may ask; this route only shapes the request.
 */

const MAX_BODY_BYTES = 8 * 1024;
// Upper bound for one answer: connect + retrieval + generation (local model may queue).
const TOTAL_TIMEOUT_MS = 120_000;
const CONNECT_TIMEOUT_MS = 15_000;

function json(status: number, error: string, message: string, headers?: Record<string, string>) {
  return NextResponse.json({ error, message }, { status, headers });
}

export async function POST(req: Request): Promise<Response> {
  if (checkSameOrigin(req.method, req.headers, appOriginFrom(process.env.NEXTAUTH_URL))) {
    return json(403, "FORBIDDEN", "Cross-origin request refused");
  }
  const session = await getServerSession(bffAuthOptions);
  const token = session?.accessToken;
  if (!token || !session?.userId) return json(401, "unauthorized", "Sign in required");
  const retry = await rateLimit(`u:${session.userId}`, BUCKETS.user);
  if (retry !== null) {
    return json(429, "rate_limited", "Too many requests", { "Retry-After": String(retry) });
  }

  let raw: string;
  try {
    raw = (await readBoundedBody(req, MAX_BODY_BYTES)) ?? "";
  } catch (err) {
    if (err instanceof BodyTooLarge) return json(413, "invalid_input", "Body too large");
    throw err;
  }
  const body = parseAskBody(raw);
  if ("error" in body) return json(body.status, body.error, body.message);
  const { channelId, question } = body;

  const upstream = new AbortController();
  const onClientAbort = () => upstream.abort();
  req.signal.addEventListener("abort", onClientAbort);
  const total = setTimeout(() => upstream.abort(), TOTAL_TIMEOUT_MS);
  const connect = setTimeout(() => upstream.abort(), CONNECT_TIMEOUT_MS);
  const cleanup = () => {
    clearTimeout(total);
    clearTimeout(connect);
    req.signal.removeEventListener("abort", onClientAbort);
  };

  let res: Response;
  try {
    res = await fetch(serviceUrl("lens", `/v1/channels/${channelId}/lens/ask`), {
      method: "POST",
      headers: { Authorization: `Bearer ${token}`, "Content-Type": "application/json", Accept: "text/event-stream" },
      body: JSON.stringify({ question }),
      signal: upstream.signal,
      cache: "no-store",
    });
  } catch {
    cleanup();
    return json(502, "upstream_unavailable", "lens is unreachable");
  }
  clearTimeout(connect);

  const type = res.headers.get("content-type") ?? "";
  if (!res.ok || !type.startsWith("text/event-stream") || !res.body) {
    cleanup();
    const failure = upstreamFailure(res.status, res.ok, await res.text().catch(() => ""));
    const headers: Record<string, string> = {};
    const ra = res.headers.get("retry-after");
    if (ra) headers["Retry-After"] = ra;
    return json(failure.status, failure.error, failure.message, headers);
  }

  const reader = res.body.getReader();
  const stream = new ReadableStream<Uint8Array>({
    async pull(controller) {
      try {
        const { done, value } = await reader.read();
        if (done) {
          cleanup();
          controller.close();
          return;
        }
        controller.enqueue(value);
      } catch {
        cleanup();
        controller.close();
      }
    },
    cancel() {
      cleanup();
      upstream.abort();
      void reader.cancel().catch(() => undefined);
    },
  });

  const out = new Headers({
    "content-type": "text/event-stream; charset=utf-8",
    "cache-control": "no-cache, no-transform",
    "x-accel-buffering": "no",
    "x-content-type-options": "nosniff",
  });
  const askId = safeAskId(res.headers.get("x-ask-id"));
  if (askId) out.set("x-ask-id", askId);
  return new Response(stream, { status: 200, headers: out });
}
