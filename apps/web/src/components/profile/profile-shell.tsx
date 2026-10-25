"use client";

import type { ReactNode } from "react";
import { useEffect } from "react";

import { AppShell } from "@/components/app-shell/app-shell";
import { ProfileNav } from "@/components/profile/profile-nav";
import { ProfilePreviewBanner } from "@/components/profile/profile-preview-banner";
import { getHomeDataset } from "@/data/home/home-fixtures";
import { useProfileDemoStore } from "@/stores/profile-demo-store";

type ProfileShellProps = {
  title: string;
  children: ReactNode;
};

/**
 * Profile experience chrome: App Shell + secondary profile nav.
 * Hydrates view models from FakeIdentityClient (API-shaped mock).
 */
export function ProfileShell({ title, children }: ProfileShellProps) {
  const dataset = getHomeDataset("returning");
  const hydrate = useProfileDemoStore((s) => s.hydrate);
  const status = useProfileDemoStore((s) => s.hydrateStatus);
  const error = useProfileDemoStore((s) => s.hydrateError);

  useEffect(() => {
    if (status === "idle") {
      void hydrate();
    }
  }, [status, hydrate]);

  return (
    <AppShell dataset={dataset} title={title}>
      <div className="flex min-h-0 flex-1 flex-col overflow-y-auto [scrollbar-width:none] [&::-webkit-scrollbar]:hidden">
        <div className="mx-auto flex w-full max-w-5xl flex-col gap-4 px-4 py-4 sm:px-6 lg:px-8">
          <header className="space-y-3">
            <p className="font-display text-xs tracking-wide text-glitch-muted">
              Your identity · Your interests · Your space
            </p>
            <p className="text-[11px] text-glitch-muted/80">
              Profile data is loaded from a mock Identity client (same DTO
              contracts as the real API).
            </p>
            <h1 className="sr-only">{title}</h1>
            <ProfileNav />
          </header>
          <ProfilePreviewBanner />
          {status === "loading" || status === "idle" ? (
            <p className="py-12 text-center text-sm text-glitch-muted">
              Loading profile…
            </p>
          ) : status === "error" ? (
            <div className="space-y-3 rounded-xl border border-destructive/40 bg-destructive/5 p-4">
              <p className="text-sm text-destructive" role="alert">
                {error ?? "Failed to load profile"}
              </p>
              <button
                type="button"
                className="text-sm text-glitch-accent underline"
                onClick={() => void hydrate()}
              >
                Retry
              </button>
            </div>
          ) : (
            children
          )}
        </div>
      </div>
    </AppShell>
  );
}
