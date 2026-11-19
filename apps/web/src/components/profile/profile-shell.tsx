"use client";

import type { ReactNode } from "react";
import { useEffect } from "react";
import { useSession } from "next-auth/react";
import { useRouter } from "next/navigation";

import { AppShell } from "@/components/app-shell/app-shell";
import { ProfileNav } from "@/components/profile/profile-nav";
import { ProfilePreviewBanner } from "@/components/profile/profile-preview-banner";
import { getHomeDataset } from "@/data/home/home-fixtures";
import { isProfileLive } from "@/lib/profile/profile-client";
import { useProfileDemoStore } from "@/stores/profile-demo-store";
import { sessionCredential } from "@/lib/bff/session-shape";

type ProfileShellProps = {
  title: string;
  children: ReactNode;
};

/**
 * Profile experience chrome: App Shell + secondary profile nav.
 * Live mode hydrates from Identity with the session access token.
 */
export function ProfileShell({ title, children }: ProfileShellProps) {
  const dataset = getHomeDataset("returning");
  const { data: session, status: authStatus } = useSession();
  const router = useRouter();
  const hydrate = useProfileDemoStore((s) => s.hydrate);
  const setAccessToken = useProfileDemoStore((s) => s.setAccessToken);
  const status = useProfileDemoStore((s) => s.hydrateStatus);
  const error = useProfileDemoStore((s) => s.hydrateError);
  const live = isProfileLive();
  const credential = sessionCredential(session);

  useEffect(() => {
    if (live) {
      if (authStatus === "loading") return;
      if (authStatus !== "authenticated" || !credential) {
        router.replace(
          `/login?callbackUrl=${encodeURIComponent("/app/profile")}`,
        );
        return;
      }
      setAccessToken(credential);
    } else {
      setAccessToken(null);
    }
    // Only the first load is automatic; after an error the user retries
    // (re-running on "error" looped against a failing Identity).
    if (status === "idle") {
      void hydrate();
    }
  }, [
    live,
    authStatus,
    credential,
    setAccessToken,
    status,
    hydrate,
    router,
  ]);

  return (
    <AppShell dataset={dataset} title={title}>
      <div className="flex min-h-0 flex-1 flex-col overflow-y-auto [scrollbar-width:none] [&::-webkit-scrollbar]:hidden">
        <div className="mx-auto flex w-full max-w-5xl flex-col gap-4 px-4 py-4 sm:px-6 lg:px-8">
          <header className="space-y-3">
            <p className="font-display text-xs tracking-wide text-glitch-muted">
              Your identity · Your interests · Your space
            </p>
            <p className="text-[11px] text-glitch-muted/80">
              {live
                ? "Profile data from Identity (session access token)."
                : "Profile data from mock Identity client (offline mode)."}
            </p>
            <h1 className="sr-only">{title}</h1>
            <ProfileNav />
          </header>
          <ProfilePreviewBanner />
          {authStatus === "loading" ||
          status === "loading" ||
          status === "idle" ? (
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
