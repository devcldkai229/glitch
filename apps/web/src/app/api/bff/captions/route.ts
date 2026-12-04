import { getServerSession } from "next-auth";
import { NextResponse } from "next/server";

import { bffAuthOptions } from "@/lib/auth";
import { BUCKETS, rateLimit } from "@/lib/bff/rate-limit";
import { serviceUrl } from "@/lib/bff/services";

/**
 * Live captions (AI-10) SSE proxy:
 * GET /api/bff/captions?session=<id>&mode=original|translated[&lang=vi|en]
 *   → Interpreter GET /v1/speech/sessions/{id}/captions.
 *
 * GET so the browser can use EventSource (same-origin cookie, no token in
 * JS). Interpreter re-checks room membership and consent every 15 s and
 * closes the stream itself when either is gone; the browser reconnects with
 * EventSource's own retry and Interpreter replays the last 30 s at most.
 */

const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;
// One stream lives at most this long; EventSource reconnects transparently.
const TOTAL_TIMEOUT_MS = 30 * 60_000;
const CONNECT_TIMEOUT_MS = 10_000;

function json(status: number, error: string, message: string, headers?: Record<string, string>) {
  return NextResponse.json({ error, message }, { status, headers });
}

export async function GET(req: Request): Promise<Response> {
  const session = await getServerSession(bffAuthOptions);
  const token = session?.accessToken;
  if (!token || !session?.userId) return json(401, "unauthorized", "Sign in required");
  const retry = await rateLimit(`u:${session.userId}`, BUCKETS.user);
  if (retry !== null) return json(429, "rate_limited", "Too many requests", { "Retry-After": String(retry) });

  const url = new URL(req.url);
  const id = url.searchParams.get("session") ?? "";
  const mode = url.searchParams.get("mode") === "original" ? "original" : "translated";
  const lang = url.searchParams.get("lang");
  if (!UUID.test(id)) return json(400, "invalid_input", "session must be a UUID");
  if (lang !== null && !/^[a-zA-Z-]{2,16}$/.test(lang)) return json(400, "invalid_input", "invalid lang");
  const qs = new URLSearchParams({ mode });
  if (lang) qs.set("lang", lang);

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
    res = await fetch(serviceUrl("interpreter", `/v1/speech/sessions/${id.toLowerCase()}/captions?${qs}`), {
      headers: { Authorization: `Bearer ${token}`, Accept: "text/event-stream" },
      signal: upstream.signal,
      cache: "no-store",
    });
  } catch {
    cleanup();
    return json(502, "upstream_unavailable", "interpreter is unreachable");
  }
  clearTimeout(connect);

  const type = res.headers.get("content-type") ?? "";
  if (!res.ok || !type.startsWith("text/event-stream") || !res.body) {
    cleanup();
    const text = await res.text().catch(() => "");
    let code = "http_error";
    let message = `interpreter answered ${res.status}`;
    try {
      const b = JSON.parse(text) as { error?: string; message?: string };
      if (b.error) code = b.error;
      if (b.message) message = b.message;
    } catch {
      /* non-JSON error body */
    }
    return json(res.ok ? 502 : res.status, code, message);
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

  return new Response(stream, {
    status: 200,
    headers: {
      "content-type": "text/event-stream; charset=utf-8",
      "cache-control": "no-cache, no-transform",
      "x-accel-buffering": "no",
      "x-content-type-options": "nosniff",
    },
  });
}
