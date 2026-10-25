"use client";

import type { ReactNode } from "react";

import { AppShell } from "@/components/app-shell/app-shell";
import { ProfileNav } from "@/components/profile/profile-nav";
import { ProfilePreviewBanner } from "@/components/profile/profile-preview-banner";
import { getHomeDataset } from "@/data/home/home-fixtures";

type ProfileShellProps = {
  title: string;
  children: ReactNode;
};

/**
 * Profile experience chrome: App Shell + secondary profile nav.
 * Uses Home fixtures for shell user chrome only — profile body is demo store.
 */
export function ProfileShell({ title, children }: ProfileShellProps) {
  const dataset = getHomeDataset("returning");

  return (
    <AppShell dataset={dataset} title={title}>
      <div className="flex min-h-0 flex-1 flex-col overflow-y-auto [scrollbar-width:none] [&::-webkit-scrollbar]:hidden">
        <div className="mx-auto flex w-full max-w-5xl flex-col gap-4 px-4 py-4 sm:px-6 lg:px-8">
          <header className="space-y-3">
            <p className="font-display text-xs tracking-wide text-glitch-muted">
              Your identity · Your interests · Your space
            </p>
            <h1 className="sr-only">{title}</h1>
            <ProfileNav />
          </header>
          <ProfilePreviewBanner />
          {children}
        </div>
      </div>
    </AppShell>
  );
}
