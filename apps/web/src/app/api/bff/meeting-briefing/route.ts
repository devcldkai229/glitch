import { getServerSession } from "next-auth";
import { NextResponse } from "next/server";

import { bffAuthOptions } from "@/lib/auth";
import { BUCKETS, rateLimit } from "@/lib/bff/rate-limit";
import { serviceUrl } from "@/lib/bff/services";

/**
 * Spoken meeting briefing (AI-11) audio proxy:
 * POST /api/bff/meeting-briefing?session=<id>
 *   → Voice Memory POST /v1/meetings/{id}/briefing/audio (audio/wav).
 *
 * The generic gateway forwards text bodies only, so the WAV needs its own
 * route. Voice Memory builds the briefing from what this user may see and
 * synthesizes it locally per request; nothing is cached here.
 */

const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;
const LANGS = new Set(["vi", "en"]);
const TIMEOUT_MS = 30_000;
const MAX_BYTES = 8 * 1024 * 1024;

function json(status: number, error: string, message: string, headers?: Record<string, string>) {
  return NextResponse.json({ error, message }, { status, headers });
}

export async function POST(req: Request): Promise<Response> {
  const session = await getServerSession(bffAuthOptions);
  const token = session?.accessToken;
  if (!token || !session?.userId) return json(401, "unauthorized", "Sign in required");
  const retry = await rateLimit(`u:${session.userId}`, BUCKETS.user);
  if (retry !== null) return json(429, "rate_limited", "Too many requests", { "Retry-After": String(retry) });

  const url = new URL(req.url);
  const id = url.searchParams.get("session") ?? "";
  if (!UUID.test(id)) return json(400, "invalid_input", "session must be a UUID");
  const lang = url.searchParams.get("lang");
  if (lang !== null && !LANGS.has(lang)) return json(400, "invalid_input", "lang must be vi or en");

  let res: Response;
  try {
    res = await fetch(serviceUrl("voicememory", `/v1/meetings/${id.toLowerCase()}/briefing/audio`), {
      method: "POST",
      headers: { Authorization: `Bearer ${token}`, "Content-Type": "application/json" },
      body: JSON.stringify(lang ? { language: lang } : {}),
      signal: AbortSignal.timeout(TIMEOUT_MS),
      cache: "no-store",
    });
  } catch {
    return json(502, "upstream_unavailable", "voice memory is unreachable");
  }
  const type = res.headers.get("content-type") ?? "";
  if (!res.ok || !type.startsWith("audio/wav")) {
    const text = await res.text().catch(() => "");
    try {
      const b = JSON.parse(text) as { error?: string; message?: string };
      return json(res.status >= 400 ? res.status : 502, b.error ?? "http_error", b.message ?? "briefing failed");
    } catch {
      return json(res.status >= 400 ? res.status : 502, "http_error", `voice memory answered ${res.status}`);
    }
  }
  const audio = await res.arrayBuffer();
  if (audio.byteLength > MAX_BYTES) return json(502, "upstream_error", "briefing too large");
  return new Response(audio, {
    status: 200,
    headers: {
      "content-type": "audio/wav",
      "cache-control": "no-store",
      "x-content-type-options": "nosniff",
      "x-briefing-language": res.headers.get("x-briefing-language") ?? "",
    },
  });
}
