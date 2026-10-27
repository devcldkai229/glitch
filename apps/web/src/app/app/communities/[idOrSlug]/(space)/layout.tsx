import { Suspense, type ReactNode } from "react";

import { CommunitySpaceLayoutClient } from "./space-layout-client";

export default function CommunitySpaceLayout({
  children,
}: {
  children: ReactNode;
}) {
  return (
    <Suspense
      fallback={
        <div className="flex min-h-svh items-center justify-center bg-glitch-bg text-sm text-glitch-muted">
          Loading workspace…
        </div>
      }
    >
      <CommunitySpaceLayoutClient>{children}</CommunitySpaceLayoutClient>
    </Suspense>
  );
}
