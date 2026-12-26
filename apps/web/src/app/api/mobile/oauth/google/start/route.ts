import { type NextRequest, NextResponse } from "next/server";

import { mobileScheme } from "@/lib/bff/mobile-session";
import { isChallenge } from "@/lib/bff/oauth-binding";
import { startGoogleSignIn } from "@/lib/bff/oauth-start";

/**
 * Starts Google sign-in for the mobile app, opened in the system browser
 * (WebBrowser.openAuthSessionAsync) with `?challenge=` = base64url(SHA-256
 * of a verifier only the app holds). /api/auth/oauth/complete sees the mobile
 * cookie and returns to `glitch://auth?code=…` (contracts/mobile-session.md).
 */
export async function GET(req: NextRequest) {
  const challenge = req.nextUrl.searchParams.get("challenge");
  if (!isChallenge(challenge)) {
    return NextResponse.redirect(new URL(`${mobileScheme()}://auth?error=invalid_input`), 303);
  }
  return startGoogleSignIn(req, { mobileChallenge: challenge, onRateLimited: `${mobileScheme()}://auth?error=rate_limited` });
}
