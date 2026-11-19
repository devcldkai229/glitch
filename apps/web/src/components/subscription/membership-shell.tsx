"use client";

import type { ReactNode } from "react";

import { AppShell } from "@/components/app-shell/app-shell";
import { getHomeDataset } from "@/data/home/home-fixtures";

export function MembershipShell({
  title,
  children,
}: {
  title: string;
  children: ReactNode;
}) {
  const dataset = getHomeDataset("returning");
  return (
    <AppShell dataset={dataset} title={title}>
      <div className="mx-auto w-full max-w-5xl px-4 py-8 sm:px-6 lg:px-8">
        {children}
      </div>
    </AppShell>
  );
}
