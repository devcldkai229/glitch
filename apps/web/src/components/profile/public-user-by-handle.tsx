"use client";

import Link from "next/link";
import { useQuery } from "@tanstack/react-query";
import { useSession } from "next-auth/react";

import { AppShell } from "@/components/app-shell/app-shell";
import { buttonVariants } from "@/components/ui/button";
import { getHomeDataset } from "@/data/home/home-fixtures";
import { getUserByHandle } from "@/lib/api/identity";
import { meToIdentityView } from "@/lib/profile/mappers";
import { cn } from "@/lib/utils";
import { sessionCredential } from "@/lib/bff/session-shape";

export function PublicUserByHandle({ handle }: { handle: string }) {
  const dataset = getHomeDataset("returning");
  const { data: session, status } = useSession();
  const accessToken = sessionCredential(session);

  const q = useQuery({
    queryKey: ["identity", "by-handle", handle],
    queryFn: async () => {
      if (!accessToken) throw new Error("Sign in required");
      return getUserByHandle(accessToken, handle);
    },
    enabled: status === "authenticated" && Boolean(accessToken) && Boolean(handle),
  });

  return (
    <AppShell dataset={dataset} title={`@${handle}`}>
      <div className="mx-auto max-w-lg px-4 py-10 sm:px-6">
        {q.isLoading || status === "loading" ? (
          <p className="text-sm text-glitch-muted">Loading profile…</p>
        ) : q.isError || !q.data ? (
          <div className="space-y-3 text-center">
            <h1 className="font-display text-xl font-semibold text-glitch-text">
              User not found
            </h1>
            <p className="text-sm text-glitch-muted">
              {q.error instanceof Error
                ? q.error.message
                : `No public profile for @${handle}.`}
            </p>
            <Link
              href="/app"
              className={cn(buttonVariants({ variant: "outline", size: "sm" }))}
            >
              Back home
            </Link>
          </div>
        ) : (
          (() => {
            const identity = meToIdentityView(q.data, []);
            return (
              <div className="space-y-4">
                <p className="text-xs text-glitch-muted">Public profile · Identity</p>
                <h1 className="font-display text-2xl font-semibold text-glitch-text">
                  {identity.displayName}
                </h1>
                <p className="font-mono text-sm text-glitch-accent">
                  @{identity.handle}
                </p>
                {identity.bio ? (
                  <p className="text-sm leading-relaxed text-glitch-muted">
                    {identity.bio}
                  </p>
                ) : null}
              </div>
            );
          })()
        )}
      </div>
    </AppShell>
  );
}
