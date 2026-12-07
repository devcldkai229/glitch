import { getServerSession } from "next-auth";
import { type NextRequest, NextResponse } from "next/server";

import { bffAuthOptions } from "@/lib/auth";
import { serviceUrl } from "@/lib/bff/services";

/**
 * GitHub OAuth callback for Lens (AI-9 C1, contract lens-api.md #5).
 * GitHub sends the browser here with `code` and `state`; this route posts them
 * to Lens with the session's access token (Lens checks the state belongs to
 * this user, exchanges the code, lists the shareable repos and revokes the
 * GitHub user token), then sends the browser to the repo picker. The pick
 * token travels in the URL fragment so it never reaches a server log or a
 * Referer header. The GitHub code never leaves this request.
 */

const CODE_RE = /^[A-Za-z0-9_-]{1,100}$/;
const STATE_RE = /^[A-Za-z0-9_-]{20,128}$/;
const UUID_RE = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;
const PICKER = "/app/lens/github";

function go(req: NextRequest, path: string, fragment: Record<string, string>) {
  const url = new URL(path, req.url);
  url.hash = new URLSearchParams(fragment).toString();
  const res = NextResponse.redirect(url, 303);
  res.headers.set("Cache-Control", "no-store");
  res.headers.set("Referrer-Policy", "no-referrer");
  return res;
}

export async function GET(req: NextRequest) {
  const q = req.nextUrl.searchParams;
  const session = await getServerSession(bffAuthOptions);
  const token = session?.accessToken;
  if (!token || !session?.userId) {
    // The state is bound to the user who started the flow; a fresh sign-in
    // cannot finish it, so the user starts again from the channel.
    return go(req, "/login", {});
  }
  if (q.get("error")) return go(req, PICKER, { error: "github_denied" });
  const code = q.get("code") ?? "";
  const state = q.get("state") ?? "";
  if (!CODE_RE.test(code) || !STATE_RE.test(state)) return go(req, PICKER, { error: "invalid_state" });

  let res: Response;
  try {
    res = await fetch(serviceUrl("lens", "/v1/github/callback"), {
      method: "POST",
      headers: { Authorization: `Bearer ${token}`, "Content-Type": "application/json", Accept: "application/json" },
      body: JSON.stringify({ code, state }),
      cache: "no-store",
      signal: AbortSignal.timeout(20_000),
    });
  } catch {
    return go(req, PICKER, { error: "unavailable" });
  }
  if (!res.ok) {
    let err = res.status >= 500 ? "unavailable" : "invalid_state";
    try {
      const b = (await res.json()) as { error?: string };
      if (typeof b.error === "string" && /^[a-z_]{1,40}$/.test(b.error)) err = b.error;
    } catch {
      /* non-JSON */
    }
    return go(req, PICKER, { error: err });
  }
  let body: { pick_token?: unknown; channel_id?: unknown };
  try {
    body = (await res.json()) as typeof body;
  } catch {
    return go(req, PICKER, { error: "unavailable" });
  }
  const pick = typeof body.pick_token === "string" ? body.pick_token : "";
  const channel = typeof body.channel_id === "string" ? body.channel_id : "";
  if (!STATE_RE.test(pick) || !UUID_RE.test(channel)) return go(req, PICKER, { error: "unavailable" });
  return go(req, PICKER, { pick, channel });
}
