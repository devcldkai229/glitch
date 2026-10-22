"use client";

import Link from "next/link";
import { useSearchParams } from "next/navigation";
import { signIn } from "next-auth/react";
import { Suspense, useState } from "react";

import { Button, buttonVariants } from "@/components/ui/button";
import { cn } from "@/lib/utils";

function LoginInner() {
  const searchParams = useSearchParams();
  const next = searchParams.get("next") || "/onboarding";
  const [busy, setBusy] = useState(false);

  const onSignIn = async () => {
    setBusy(true);
    try {
      await signIn("cognito", { callbackUrl: next });
    } finally {
      setBusy(false);
    }
  };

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
          Continue with Cognito Hosted UI to open a secure session, then finish
          onboarding.
        </p>
        <div className="mt-8 flex flex-col gap-3">
          <Button
            className="h-10 w-full"
            onClick={onSignIn}
            disabled={busy}
          >
            {busy ? "Redirecting…" : "Sign in with Cognito"}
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

export default function LoginPage() {
  return (
    <Suspense
      fallback={
        <main className="flex min-h-svh items-center justify-center bg-glitch-bg text-glitch-muted">
          Loading…
        </main>
      }
    >
      <LoginInner />
    </Suspense>
  );
}
