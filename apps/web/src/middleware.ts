import { withAuth, type NextRequestWithAuth } from "next-auth/middleware";
import { type NextFetchEvent, type NextRequest, NextResponse } from "next/server";

import { decideMobileRequest, MOBILE_SESSION_HEADER } from "@/lib/bff/mobile-session";

/**
 * Every /app/* page and onboarding needs a session; those screens read real
 * data through the BFF.
 */
const pageAuth = withAuth({
  pages: {
    signIn: "/login",
  },
  callbacks: {
    authorized: ({ token }) => !!token,
  },
});

/**
 * /api/*: the mobile app sends its session as a header (GL-ADR-069); turn it
 * into the session cookie for this request so the BFF routes, which read the
 * session through getServerSession, work unchanged. The route still decrypts
 * and checks the session; a forged value reads as signed out.
 */
function mobileApi(req: NextRequest) {
  const secure = process.env.NEXTAUTH_URL?.startsWith("https://") ?? false;
  const decision = decideMobileRequest(
    req.nextUrl.pathname,
    req.headers.get(MOBILE_SESSION_HEADER),
    req.headers.get("cookie"),
    secure,
  );
  if (decision.kind === "pass") return NextResponse.next();
  if (decision.kind === "reject") {
    return NextResponse.json(
      { error: decision.error, message: decision.message },
      { status: decision.status, headers: { "Cache-Control": "no-store" } },
    );
  }
  const headers = new Headers(req.headers);
  headers.delete(MOBILE_SESSION_HEADER);
  headers.set("cookie", decision.cookie);
  return NextResponse.next({ request: { headers } });
}

export default function middleware(req: NextRequest, event: NextFetchEvent) {
  if (req.nextUrl.pathname.startsWith("/api/")) return mobileApi(req);
  return pageAuth(req as NextRequestWithAuth, event);
}

export const config = {
  // Never match static assets. API routes run the middleware only when the
  // mobile session header is present (BFF handlers answer 401 themselves).
  matcher: [
    "/onboarding",
    "/onboarding/complete",
    "/onboarding/complete/:path*",
    "/app/:path*",
    { source: "/api/:path*", has: [{ type: "header", key: "x-glitch-mobile-session" }] },
  ],
};
