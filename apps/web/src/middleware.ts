import { withAuth } from "next-auth/middleware";

export default withAuth({
  pages: {
    signIn: "/login",
  },
});

export const config = {
  // Protect onboarding + authenticated app shell. Never match static assets.
  matcher: [
    "/onboarding",
    "/onboarding/complete",
    "/onboarding/complete/:path*",
    "/app/:path*",
  ],
};
