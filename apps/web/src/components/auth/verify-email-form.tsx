"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useState } from "react";

import { OtpInput } from "@/components/auth/otp-input";
import { Button, buttonVariants } from "@/components/ui/button";
import { cn } from "@/lib/utils";
import { useAuthPreviewStore } from "@/stores/auth-preview-store";

export function VerifyEmailForm() {
  const router = useRouter();
  const previewEmail = useAuthPreviewStore((s) => s.previewEmail);
  const [code, setCode] = useState("");
  const [error, setError] = useState<string | null>(null);

  const emailDisplay = previewEmail ?? "your email";

  const onPreviewContinue = (e: React.FormEvent) => {
    e.preventDefault();
    if (!/^\d{6}$/.test(code)) {
      setError("Enter the 6-digit code");
      return;
    }
    setError(null);
    // Frontend preview only — does not verify with Cognito.
    router.push("/onboarding");
  };

  return (
    <div>
      <p className="text-xs font-medium tracking-wide text-glitch-accent">
        One quick check
      </p>
      <h1 className="mt-2 font-display text-2xl font-semibold tracking-tight text-glitch-text sm:text-3xl">
        Check your inbox.
      </h1>
      <p className="mt-2 text-sm leading-relaxed text-glitch-muted sm:text-base">
        Enter the 6-digit code sent to your email to verify your account.
      </p>
      <p className="mt-4 text-sm text-glitch-text">
        Preview email:{" "}
        <span className="font-medium text-glitch-accent">{emailDisplay}</span>
      </p>

      <form onSubmit={onPreviewContinue} className="mt-8 space-y-6" noValidate>
        <OtpInput
          value={code}
          onChange={(v) => {
            setCode(v);
            if (error) setError(null);
          }}
          error={!!error}
        />
        {error && (
          <p className="text-sm text-destructive" role="alert">
            {error}
          </p>
        )}

        <Button type="submit" className="h-11 w-full" disabled={code.length < 6}>
          Preview onboarding →
        </Button>
        <p className="text-center text-xs text-glitch-muted">
          UI preview only — does not verify a real code.
        </p>
      </form>

      <div className="mt-8 flex flex-col items-center gap-3 text-sm">
        <button
          type="button"
          className="text-glitch-muted underline-offset-4 hover:text-glitch-text hover:underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-glitch-accent"
          onClick={() => {
            /* Preview: no backend resend */
          }}
        >
          Resend code
        </button>
        <p className="text-xs text-glitch-muted/80">
          Resend is UI-only in this preview — no email is sent.
        </p>
        <Link
          href="/register"
          className={cn(
            buttonVariants({ variant: "link" }),
            "h-auto p-0 text-glitch-accent",
          )}
        >
          Change email
        </Link>
      </div>
    </div>
  );
}
