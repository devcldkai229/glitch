import type { Metadata } from "next";
import { Suspense } from "react";

import { HomeApp } from "@/app/app/home-app";

export const metadata: Metadata = {
  title: "Home",
  description: "Your GLITCH space — conversations, communities, and discovery.",
};

function HomeFallback() {
  return (
    <div className="flex min-h-svh items-center justify-center bg-glitch-bg text-sm text-glitch-muted">
      Loading your space…
    </div>
  );
}

/**
 * Authenticated Home (presentation fixtures).
 * Dev preview for empty state: `/app?view=new` — does not bypass auth or mutate sessions.
 */
export default function AppHomePage() {
  return (
    <Suspense fallback={<HomeFallback />}>
      <HomeApp />
    </Suspense>
  );
}
