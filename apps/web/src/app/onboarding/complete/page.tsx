"use client";

import Link from "next/link";
import { useSession } from "next-auth/react";
import { useEffect, useState } from "react";

import { buttonVariants } from "@/components/ui/button";
import { getMe, type MeProfile } from "@/lib/api/identity";
import { normalizeApiError } from "@/lib/api/errors";
import { cn } from "@/lib/utils";
import { useOnboardingStore } from "@/stores/onboarding-store";

export default function OnboardingCompletePage() {
  const { data: session, status } = useSession();
  const resetDraft = useOnboardingStore((s) => s.resetDraft);
  const [profile, setProfile] = useState<MeProfile | null>(null);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    if (status !== "authenticated" || !session?.accessToken) return;
    let cancelled = false;
    (async () => {
      try {
        const me = await getMe(session.accessToken!);
        if (!cancelled) {
          setProfile(me);
          resetDraft();
        }
      } catch (err) {
        if (!cancelled) {
          setError(normalizeApiError(err).message);
        }
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [status, session?.accessToken, resetDraft]);

  return (
    <main className="flex min-h-svh flex-col items-center justify-center bg-glitch-bg px-5 text-center text-glitch-text">
      <p className="text-xs font-medium tracking-wide text-glitch-accent">
        You&apos;re in
      </p>
      <h1 className="mt-3 max-w-md font-display text-3xl font-semibold tracking-tight sm:text-4xl">
        Onboarding saved.
      </h1>
      {profile ? (
        <p className="mt-4 max-w-md text-sm leading-relaxed text-glitch-muted sm:text-base">
          Welcome,{" "}
          <span className="font-medium text-glitch-text">
            {profile.display_name}
          </span>{" "}
          (@{profile.handle}). Your profile and interests are persisted.
          {profile.onboarding_completed_at
            ? " Onboarding is marked complete."
            : ""}
        </p>
      ) : error ? (
        <p className="mt-4 max-w-md text-sm text-destructive" role="alert">
          {error}
        </p>
      ) : (
        <p className="mt-4 max-w-md text-sm text-glitch-muted">
          Loading your saved profile…
        </p>
      )}
      <div className="mt-10 flex flex-wrap items-center justify-center gap-3">
        <Link
          href="/"
          className={cn(buttonVariants({ size: "lg" }), "h-11 px-5")}
        >
          Back to home
        </Link>
        <Link
          href="/onboarding"
          className={cn(
            buttonVariants({ size: "lg", variant: "outline" }),
            "h-11 px-5",
          )}
        >
          Review onboarding
        </Link>
      </div>
      <p className="mt-6 max-w-sm text-xs text-glitch-muted">
        App home (/app) is not implemented yet — you&apos;ll land there once the
        dashboard ships.
      </p>
    </main>
  );
}
