import { withAuth } from "next-auth/middleware";

/**
 * Every /app/* page and onboarding needs a session. The fixture-preview
 * bypass (membership, notifications, community space) is gone now that those
 * screens read real data through the BFF; public design previews stay under
 * /ui-preview/*, outside this matcher.
 */
export default withAuth({
  pages: {
    signIn: "/login",
  },
  callbacks: {
    authorized: ({ token }) => !!token,
  },
});

export const config = {
  // Never match static assets or API routes (BFF handlers answer 401 themselves).
  matcher: [
    "/onboarding",
    "/onboarding/complete",
    "/onboarding/complete/:path*",
    "/app/:path*",
  ],
};
