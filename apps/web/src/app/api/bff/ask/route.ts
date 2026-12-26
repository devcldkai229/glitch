import { getServerSession } from "next-auth";
import { NextResponse } from "next/server";

import { bffAuthOptions } from "@/lib/auth";
import { BUCKETS, rateLimit } from "@/lib/bff/rate-limit";
import { appOriginFrom, BodyTooLarge, checkSameOrigin, readBoundedBody } from "@/lib/bff/request-guard";
import { serviceUrl } from "@/lib/bff/services";

/**
 * Ask (AI-2) SSE proxy: POST /api/bff/ask → Search POST /v1/ask.
 * The generic gateway buffers responses; this route passes the event stream
 * through chunk by chunk so evidence and tokens reach the browser as they are
 * produced. The client aborting (closing the panel, navigating away) aborts
 * the upstream request, which stops generation in Search.
 */

const MAX_BODY_BYTES = 8 * 1024;
// Upper bound for one answer: connect + retrieval + generation.
const TOTAL_TIMEOUT_MS = 90_000;
const CONNECT_TIMEOUT_MS = 10_000;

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

  let body: string;
  try {
    body = (await readBoundedBody(req, MAX_BODY_BYTES)) ?? "";
  } catch (err) {
    if (err instanceof BodyTooLarge) return json(413, "invalid_input", "Body too large");
    throw err;
  }

  if (!body) return json(400, "invalid_input", "Body required");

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
    res = await fetch(serviceUrl("search", "/v1/ask"), {
      method: "POST",
      headers: { Authorization: `Bearer ${token}`, "Content-Type": "application/json", Accept: "text/event-stream" },
      body,
      signal: upstream.signal,
      cache: "no-store",
    });
  } catch {
    cleanup();
    return json(502, "upstream_unavailable", "search is unreachable");
  }
  clearTimeout(connect);

  const type = res.headers.get("content-type") ?? "";
  if (!res.ok || !type.startsWith("text/event-stream") || !res.body) {
    cleanup();
    const text = await res.text().catch(() => "");
    let code = "http_error";
    let message = `search answered ${res.status}`;
    try {
      const b = JSON.parse(text) as { error?: string; message?: string };
      if (b.error) code = b.error;
      if (b.message) message = b.message;
    } catch {
      /* non-JSON error body */
    }
    const headers: Record<string, string> = {};
    const ra = res.headers.get("retry-after");
    if (ra) headers["Retry-After"] = ra;
    return json(res.ok ? 502 : res.status, code, message, headers);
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
  const askId = res.headers.get("x-ask-id");
  if (askId) out.set("x-ask-id", askId);
  return new Response(stream, { status: 200, headers: out });
}
