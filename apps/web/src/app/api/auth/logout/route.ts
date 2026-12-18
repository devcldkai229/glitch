import { getToken } from "next-auth/jwt";
import { type NextRequest, NextResponse } from "next/server";

import { endIdentitySession } from "@/lib/bff/end-session";

/**
 * Clears the GLITCH NextAuth session, marks this device signed out in
 * Identity and revokes the refresh-token family at Identity (best effort).
 * The client then loads /login with a full page load (drops cached data).
 */
export async function POST(req: NextRequest) {
  const secret = process.env.NEXTAUTH_SECRET;
  const token = await getToken({ req, secret });

  // Mark this device signed out and revoke the refresh family (best effort).
  await endIdentitySession(token);

  const res = NextResponse.json({ ok: true });

  const cookieNames = [
    "next-auth.session-token",
    "__Secure-next-auth.session-token",
    "next-auth.csrf-token",
    "__Host-next-auth.csrf-token",
    "next-auth.callback-url",
    "__Secure-next-auth.callback-url",
  ];
  // Also clear chunked session cookies (next-auth.session-token.0 …).
  for (let i = 0; i < 10; i++) {
    cookieNames.push(`next-auth.session-token.${i}`);
    cookieNames.push(`__Secure-next-auth.session-token.${i}`);
  }
  for (const name of cookieNames) {
    // Browsers ignore a __Secure-/__Host- cookie set without Secure, which
    // would leave the session cookie in place on https.
    res.cookies.set(name, "", {
      httpOnly: true,
      sameSite: "lax",
      path: "/",
      secure: name.startsWith("__"),
      maxAge: 0,
    });
  }

  return res;
}
