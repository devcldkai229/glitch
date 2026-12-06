import { withAuth } from "next-auth/middleware";

/**
 * Every /app/* page and onboarding needs a session; those screens read real
 * data through the BFF.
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
