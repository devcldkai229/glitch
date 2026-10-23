import { withAuth } from "next-auth/middleware";

export default withAuth({
  pages: {
    signIn: "/login",
  },
});

export const config = {
  // Protect onboarding pages only — never static files under /onboarding/*
  matcher: ["/onboarding", "/onboarding/complete", "/onboarding/complete/:path*"],
};
