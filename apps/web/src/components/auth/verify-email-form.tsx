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
import { useT } from "@/i18n/provider";

export function VerifyEmailForm() {
  const t = useT();
  const router = useRouter();
  const previewEmail = useAuthPreviewStore((s) => s.previewEmail);
  const verificationTicket = useAuthPreviewStore((s) => s.verificationTicket);
  const [code, setCode] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [info, setInfo] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);
  const [resending, setResending] = useState(false);

  const emailDisplay = previewEmail ?? "your email";

  const onSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!previewEmail) {
      setError(t("auth.verify.missingEmail"));
      return;
    }
    if (!/^\d{6}$/.test(code)) {
      setError(t("auth.validation.code"));
      return;
    }
    setError(null);
    setInfo(null);
    setSubmitting(true);
    try {
      await verifyEmail(previewEmail, code, verificationTicket);
      router.push("/login?next=/onboarding");
    } catch (err) {
      const apiErr = normalizeApiError(err);
      if (apiErr.code === "invalid_code") {
        setError(t("auth.verify.invalidCode"));
      } else if (apiErr.code === "already_confirmed") {
        setInfo(t("auth.verify.alreadyConfirmed"));
        router.push("/login?next=/onboarding");
      } else if (apiErr.code === "rate_limited") {
        setError(t("auth.errors.rateLimited"));
      } else {
        setError(t("auth.verify.failed"));
      }
    } finally {
      setSubmitting(false);
    }
  };

  const onResend = async () => {
    if (!previewEmail) {
      setError(t("auth.verify.missingEmail"));
      return;
    }
    setError(null);
    setInfo(null);
    setResending(true);
    try {
      await resendVerification(previewEmail);
      setInfo(t("auth.verify.resent"));
    } catch (err) {
      const apiErr = normalizeApiError(err);
      if (apiErr.code === "already_confirmed") {
        setInfo(t("auth.verify.alreadyConfirmed"));
      } else if (apiErr.code === "rate_limited") {
        setError(t("auth.verify.tooManyResends"));
      } else {
        setError(t("auth.verify.resendFailed"));
      }
    } finally {
      setResending(false);
    }
  };

  return (
    <div>
      <p className="text-xs font-medium tracking-wide text-glitch-accent">
        {t("auth.verify.eyebrow")}
      </p>
      <h1 className="mt-2 font-display text-2xl font-semibold tracking-tight text-glitch-text sm:text-3xl">
        {t("auth.verify.title")}
      </h1>
      <p className="mt-2 text-sm leading-relaxed text-glitch-muted sm:text-base">
        {t("auth.verify.subtitle")}
      </p>
      <p className="mt-4 text-sm text-glitch-text">
        {t("auth.verify.emailLabel")}{" "}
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
          {submitting ? t("auth.verify.submitting") : `${t("auth.verify.submit")} →`}
        </Button>
      </form>

      <div className="mt-8 flex flex-col items-center gap-3 text-sm">
        <button
          type="button"
          disabled={resending || !previewEmail}
          className="text-glitch-muted underline-offset-4 hover:text-glitch-text hover:underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-glitch-accent disabled:opacity-50"
          onClick={onResend}
        >
          {resending ? t("auth.verify.resending") : t("auth.verify.resend")}
        </button>
        <Link
          href="/register"
          className={cn(
            buttonVariants({ variant: "link" }),
            "h-auto p-0 text-glitch-accent",
          )}
        >
          {t("auth.verify.changeEmail")}
        </Link>
      </div>
    </div>
  );
}
