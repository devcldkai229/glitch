import { getToken } from "next-auth/jwt";
import { type NextRequest, NextResponse } from "next/server";

import {
  cognitoHostedLogoutUrl,
  revokeRefreshToken,
} from "@/lib/cognito-token";
import { identityUrl } from "@/lib/identity-url";
import { sessionHash } from "@/lib/session-device";

/**
 * Clears the GLITCH NextAuth session, marks this device signed out in
 * Identity and best-effort revokes the Cognito refresh token. The client
 * then loads the returned Hosted UI logout URL (clears the Cognito/Google
 * cookie) or /login with a full page load (drops cached data).
 */
export async function POST(req: NextRequest) {
  const secret = process.env.NEXTAUTH_SECRET;
  const token = await getToken({ req, secret });

  const issuer = process.env.COGNITO_ISSUER ?? "";
  const clientId = process.env.COGNITO_CLIENT_ID ?? "";
  const refresh =
    typeof token?.refreshToken === "string" ? token.refreshToken : "";

  // Mark this device signed out in the account's session list.
  if (typeof token?.accessToken === "string" && typeof token?.sid === "string") {
    try {
      await fetch(identityUrl("/me/sessions/current"), {
        method: "DELETE",
        headers: { Authorization: `Bearer ${token.accessToken}`, "X-Glitch-Session-Hash": sessionHash(token.sid) },
        signal: AbortSignal.timeout(3_000),
      });
    } catch {
      // Best-effort; still clear app session.
    }
  }

  if (refresh && issuer && clientId) {
    try {
      await revokeRefreshToken({
        issuer,
        clientId,
        refreshToken: refresh,
      });
    } catch {
      // Best-effort; still clear app session.
    }
  }

  const res = NextResponse.json({
    ok: true,
    cognitoLogoutUrl: buildHostedLogout(),
  });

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

function buildHostedLogout(): string | undefined {
  const domain = process.env.COGNITO_DOMAIN;
  const clientId = process.env.COGNITO_CLIENT_ID;
  const logoutUri =
    process.env.COGNITO_LOGOUT_URI ||
    process.env.NEXTAUTH_URL ||
    "http://localhost:3000";
  if (!domain || !clientId) {
    return undefined;
  }
  return cognitoHostedLogoutUrl({
    domain,
    clientId,
    logoutUri,
  });
}
