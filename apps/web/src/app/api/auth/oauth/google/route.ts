import { type NextRequest } from "next/server";

import { startGoogleSignIn } from "@/lib/bff/oauth-start";

/** Starts Google sign-in for the web (see lib/bff/oauth-start.ts). */
export async function GET(req: NextRequest) {
  return startGoogleSignIn(req, { mobileChallenge: null, onRateLimited: "/login?error=rate_limited" });
}
