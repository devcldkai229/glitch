"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useState } from "react";

import { OtpInput } from "@/components/auth/otp-input";
import { Button, buttonVariants } from "@/components/ui/button";
import { resendVerification, verifyEmail } from "@/lib/api/identity";
import { normalizeApiError } from "@/lib/api/errors";
import { cn } from "@/lib/utils";
import { useAuthPreviewStore } from "@/stores/auth-preview-store";

export function VerifyEmailForm() {
  const router = useRouter();
  const previewEmail = useAuthPreviewStore((s) => s.previewEmail);
  const [code, setCode] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [info, setInfo] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);
  const [resending, setResending] = useState(false);

  const emailDisplay = previewEmail ?? "your email";

  const onSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!previewEmail) {
      setError("Missing email — go back and register again.");
      return;
    }
    if (!/^\d{6}$/.test(code)) {
      setError("Enter the 6-digit code");
      return;
    }
    setError(null);
    setInfo(null);
    setSubmitting(true);
    try {
      await verifyEmail(previewEmail, code);
      router.push("/login?next=/onboarding");
    } catch (err) {
      const apiErr = normalizeApiError(err);
      if (apiErr.code === "invalid_code") {
        setError("Invalid or expired code. Request a new one if needed.");
      } else if (apiErr.code === "already_confirmed") {
        setInfo("Email already confirmed. Sign in to continue.");
        router.push("/login?next=/onboarding");
      } else if (apiErr.code === "rate_limited") {
        setError("Too many attempts. Try again later.");
      } else {
        setError(apiErr.message || "Verification failed.");
      }
    } finally {
      setSubmitting(false);
    }
  };

  const onResend = async () => {
    if (!previewEmail) {
      setError("Missing email — go back and register again.");
      return;
    }
    setError(null);
    setInfo(null);
    setResending(true);
    try {
      await resendVerification(previewEmail);
      setInfo("A new code was sent if the account is pending verification.");
    } catch (err) {
      const apiErr = normalizeApiError(err);
      if (apiErr.code === "already_confirmed") {
        setInfo("Email already confirmed. Sign in to continue.");
      } else if (apiErr.code === "rate_limited") {
        setError("Too many resend attempts. Try again later.");
      } else {
        setError(apiErr.message || "Could not resend code.");
      }
    } finally {
      setResending(false);
    }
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
        Email:{" "}
        <span className="font-medium text-glitch-accent">{emailDisplay}</span>
      </p>

      <form onSubmit={onSubmit} className="mt-8 space-y-6" noValidate>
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
        {info && (
          <p className="text-sm text-glitch-accent" role="status">
            {info}
          </p>
        )}

        <Button
          type="submit"
          className="h-11 w-full"
          disabled={code.length < 6 || submitting}
        >
          {submitting ? "Verifying…" : "Verify email →"}
        </Button>
      </form>

      <div className="mt-8 flex flex-col items-center gap-3 text-sm">
        <button
          type="button"
          disabled={resending || !previewEmail}
          className="text-glitch-muted underline-offset-4 hover:text-glitch-text hover:underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-glitch-accent disabled:opacity-50"
          onClick={onResend}
        >
          {resending ? "Sending…" : "Resend code"}
        </button>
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
