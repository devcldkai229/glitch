/**
 * Server-only session access for BFF route handlers.
 */

import { getServerSession } from "next-auth";
import { NextResponse } from "next/server";

import { bffAuthOptions } from "@/lib/auth";

/** The session's access token (issued by Identity), or a ready 401 response. */
export async function requireToken(): Promise<{ token: string } | { response: Response }> {
  const session = await getServerSession(bffAuthOptions);
  const token = session?.accessToken;
  if (!token) {
    return { response: NextResponse.json({ error: "unauthorized", message: "Sign in required" }, { status: 401 }) };
  }
  return { token };
}

/** JSON response that is never cached by the browser or a proxy (per-user data). */
export function privateJson(body: unknown, status = 200): Response {
  return NextResponse.json(body, { status, headers: { "Cache-Control": "private, no-store" } });
}
