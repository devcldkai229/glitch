"use client";

import type { ReactNode } from "react";
import { useEffect } from "react";
import { useSession } from "next-auth/react";

import { ErrorState, ListSkeleton } from "@/components/common/states";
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
            {!live ? (
              <p className="inline-flex rounded-full bg-glitch-warning/15 px-2.5 py-0.5 text-[11px] font-medium text-glitch-warning">
                Offline demo data
              </p>
            ) : null}
            <h1 className="sr-only">{title}</h1>
            <ProfileNav />
          </header>
          <ProfilePreviewBanner />
          {authStatus === "loading" ||
          status === "loading" ||
          status === "idle" ? (
            <div className="space-y-4 rounded-2xl border border-glitch-border/70 bg-glitch-surface p-6">
              <ListSkeleton rows={4} />
            </div>
          ) : status === "error" ? (
            <ErrorState
              title="Couldn't load your profile"
              description={error ?? "Check your connection and try again."}
              onRetry={() => void hydrate()}
              className="rounded-2xl border border-glitch-border/70 bg-glitch-surface"
            />
          ) : (
            children
          )}
        </div>
      </div>
    </AppShell>
  );
}
