import type { Metadata } from "next";
import Link from "next/link";

import { Button, buttonVariants } from "@/components/ui/button";
import { cn } from "@/lib/utils";

export const metadata: Metadata = {
  title: "Sign In",
  description: "Sign in to GLITCH - authentication is coming soon.",
};

export default function LoginPage() {
  return (
    <main className="flex min-h-svh flex-col items-center justify-center bg-glitch-bg px-4">
      <div className="w-full max-w-md rounded-xl border border-glitch-border bg-glitch-surface p-8 text-center">
        <Link
          href="/"
          className="font-display text-xl font-semibold text-glitch-text focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-glitch-accent"
        >
          GLITCH
        </Link>
        <h1 className="mt-6 font-display text-2xl font-semibold text-glitch-text">
          Sign In
        </h1>
        <p className="mt-3 text-sm leading-relaxed text-glitch-muted">
          Authentication is not wired up yet. Account access will connect to our
          identity service in a later release.
        </p>
        <div className="mt-8 flex flex-col gap-3">
          <Button disabled className="h-10 w-full opacity-60">
            Sign in (coming soon)
          </Button>
          <Link
            href="/"
            className={cn(
              buttonVariants({ variant: "outline" }),
              "h-10 w-full",
            )}
          >
            Back to home
          </Link>
        </div>
        <p className="mt-6 text-xs text-glitch-muted">
          Need an account?{" "}
          <Link href="/register" className="text-glitch-accent hover:underline">
            Get started
          </Link>
        </p>
      </div>
    </main>
  );
}
