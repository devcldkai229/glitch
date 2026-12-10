import { getServerSession } from "next-auth";
import { type NextRequest, NextResponse } from "next/server";

import { bffAuthOptions } from "@/lib/auth";
import { serviceUrl } from "@/lib/bff/services";
import { callbackFailure, callbackInput, pickFragment } from "@/lib/lens/bff";

/**
 * GitHub OAuth callback for Lens (AI-9 C1, contract lens-api.md #5).
 * GitHub sends the browser here with `code` and `state`; this route posts them
 * to Lens with the session's access token (Lens checks the state belongs to
 * this user, exchanges the code, lists the shareable repos and revokes the
 * GitHub user token), then sends the browser to the repo picker. The pick
 * token travels in the URL fragment so it never reaches a server log or a
 * Referer header. The GitHub code never leaves this request.
 */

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
  const input = callbackInput(q);
  if ("error" in input) return go(req, PICKER, { error: input.error });
  const { code, state } = input;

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
    const b: unknown = await res.json().catch(() => null);
    return go(req, PICKER, { error: callbackFailure(res.status, b) });
  }
  const body: unknown = await res.json().catch(() => null);
  return go(req, PICKER, pickFragment(body));
}
