import { withAuth } from "next-auth/middleware";

export default withAuth({
  pages: {
    signIn: "/login",
  },
});

export const config = {
  // Include bare /onboarding (not only nested paths).
  matcher: ["/onboarding", "/onboarding/:path*"],
};
