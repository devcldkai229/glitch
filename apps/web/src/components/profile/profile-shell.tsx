"use client";

import type { ReactNode } from "react";
import { useEffect } from "react";
import { useAppSession } from "@/hooks/use-app-session";

import { ErrorState, ListSkeleton } from "@/components/common/states";
import { useRouter } from "next/navigation";

import { AppShell } from "@/components/app-shell/app-shell";
import { ProfileNav } from "@/components/profile/profile-nav";
import { useT } from "@/i18n/provider";
import { useProfileStore } from "@/stores/profile-store";
import { sessionCredential } from "@/lib/bff/session-shape";

type ProfileShellProps = {
  title: string;
  children: ReactNode;
};

/**
 * Profile experience chrome: App Shell + secondary profile nav.
 * Hydrates from Identity with the session access token.
 */
export function ProfileShell({ title, children }: ProfileShellProps) {
  const { data: session, status: authStatus } = useAppSession();
  const router = useRouter();
  const hydrate = useProfileStore((s) => s.hydrate);
  const setAccessToken = useProfileStore((s) => s.setAccessToken);
  const status = useProfileStore((s) => s.hydrateStatus);
  const t = useT();
  const credential = sessionCredential(session);

  useEffect(() => {
    if (authStatus === "loading") return;
    if (authStatus !== "authenticated" || !credential) {
      router.replace(`/login?callbackUrl=${encodeURIComponent("/app/profile")}`);
      return;
    }
    setAccessToken(credential);
    // Only the first load is automatic; after an error the user retries
    // (re-running on "error" looped against a failing Identity).
    if (status === "idle") {
      void hydrate();
    }
  }, [
    authStatus,
    credential,
    setAccessToken,
    status,
    hydrate,
    router,
  ]);

  return (
    <AppShell title={title}>
      <div className="flex min-h-0 flex-1 flex-col overflow-y-auto [scrollbar-width:none] [&::-webkit-scrollbar]:hidden">
        <div className="mx-auto flex w-full max-w-5xl flex-col gap-4 px-4 py-4 sm:px-6 lg:px-8">
          <header className="space-y-3">
            <h1 className="sr-only">{t(title)}</h1>
            <ProfileNav />
          </header>
          {authStatus === "loading" ||
          status === "loading" ||
          status === "idle" ? (
            <div className="space-y-4 rounded-2xl border border-glitch-border/70 bg-glitch-surface p-6">
              <ListSkeleton rows={4} />
            </div>
          ) : status === "error" ? (
            <ErrorState
              title={t("profileSettings.loadFailed")}
              description={t("states.errorBody")}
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
