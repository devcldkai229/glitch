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
      <div className="min-h-0 flex-1 overflow-y-auto">{children}</div>
    </AppShell>
  );
}
