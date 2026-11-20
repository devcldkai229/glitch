"use client";

import type { ReactNode } from "react";

import { AppShell } from "@/components/app-shell/app-shell";

export function MembershipShell({
  title,
  children,
}: {
  title: string;
  children: ReactNode;
}) {
  return (
    <AppShell title={title}>
      <div className="mx-auto w-full max-w-5xl px-4 py-8 sm:px-6 lg:px-8">
        {children}
      </div>
    </AppShell>
  );
}
