"use client";

import type { ReactNode } from "react";

import { AppShell } from "@/components/app-shell/app-shell";

/** App chrome for community routes outside a workspace (discover, detail, create). */
export function CommunityShell({
  title,
  children,
}: {
  title: string;
  children: ReactNode;
}) {
  return (
    <AppShell title={title}>
      {/* One scroll area: a page that scrolls its own <main> (Discover, Live)
          gets the full height and scrolls itself; anything else scrolls here. */}
      <div className="relative flex min-h-0 min-w-0 flex-1 flex-col overflow-y-auto [&>main]:min-h-0">{children}</div>
    </AppShell>
  );
}
