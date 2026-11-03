import { withAuth } from "next-auth/middleware";

/**
 * TEMP (Membership / Messaging / Notification fixture QA): allow unauthenticated
 * access to local preview routes. Remove before production auth hardening.
 */
function isLocalFixturePreviewBypass(pathname: string): boolean {
  if (
    pathname === "/app/membership" ||
    pathname.startsWith("/app/membership/")
  ) {
    return true;
  }
  if (
    pathname === "/app/notifications" ||
    pathname.startsWith("/app/notifications/")
  ) {
    // Includes /app/notifications/settings
    return true;
  }
  if (
    pathname === "/app/profile/settings/membership" ||
    pathname.startsWith("/app/profile/settings/membership/") ||
    pathname === "/app/profile/settings/notifications" ||
    pathname.startsWith("/app/profile/settings/notifications/")
  ) {
    return true;
  }
  if (
    /^\/app\/communities\/[^/]+\/settings\/membership(\/|$)/.test(pathname)
  ) {
    return true;
  }
  // Channel viewport + community space shell (fixture messaging UI).
  return /^\/app\/communities\/[^/]+(\/|$)/.test(pathname);
}

export default withAuth({
  pages: {
    signIn: "/login",
  },
  callbacks: {
    authorized: ({ token, req }) => {
      if (isLocalFixturePreviewBypass(req.nextUrl.pathname)) {
        return true;
      }
      return !!token;
    },
  },
});

export const config = {
  // Protect onboarding + authenticated app shell. Never match static assets.
  // /ui-preview/* is intentionally outside this matcher (public DEV previews).
  matcher: [
    "/onboarding",
    "/onboarding/complete",
    "/onboarding/complete/:path*",
    "/app/:path*",
  ],
};
