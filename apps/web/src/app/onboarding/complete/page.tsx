import type { Metadata } from "next";
import Link from "next/link";

import { buttonVariants } from "@/components/ui/button";
import { cn } from "@/lib/utils";

export const metadata: Metadata = {
  title: "Preview complete",
  description: "Onboarding UI preview finished — not authenticated.",
};

export default function OnboardingCompletePage() {
  return (
    <main className="flex min-h-svh flex-col items-center justify-center bg-glitch-bg px-5 text-center text-glitch-text">
      <p className="text-xs font-medium tracking-wide text-glitch-accent">
        Frontend preview
      </p>
      <h1 className="mt-3 max-w-md font-display text-3xl font-semibold tracking-tight sm:text-4xl">
        That&apos;s the onboarding experience.
      </h1>
      <p className="mt-4 max-w-md text-sm leading-relaxed text-glitch-muted sm:text-base">
        No account was created and no Cognito session was started. When Identity
        is wired, this step will finish real registration and drop you into your
        space.
      </p>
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
          Replay onboarding
        </Link>
      </div>
    </main>
  );
}
