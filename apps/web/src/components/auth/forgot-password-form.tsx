"use client";

import { zodResolver } from "@hookform/resolvers/zod";
import Link from "next/link";
import { useState } from "react";
import { useForm } from "react-hook-form";

import { Button, buttonVariants } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import {
  confirmPasswordReset,
  forgotPassword,
} from "@/lib/api/identity";
import { normalizeApiError } from "@/lib/api/errors";
import {
  forgotPasswordFormSchema,
  type ForgotPasswordFormValues,
} from "@/lib/validations/auth";
import { cn } from "@/lib/utils";

export function ForgotPasswordForm() {
  const [sendingCode, setSendingCode] = useState(false);
  const [submitting, setSubmitting] = useState(false);
  const [codeSentNote, setCodeSentNote] = useState<string | null>(null);
  const [formError, setFormError] = useState<string | null>(null);
  const [done, setDone] = useState(false);

  const {
    register,
    handleSubmit,
    getValues,
    trigger,
    formState: { errors },
  } = useForm<ForgotPasswordFormValues>({
    resolver: zodResolver(forgotPasswordFormSchema),
    defaultValues: { email: "", code: "" },
    mode: "onSubmit",
  });

  const onSendCode = async () => {
    setFormError(null);
    setCodeSentNote(null);
    const emailOk = await trigger("email");
    if (!emailOk) return;
    const email = getValues("email").trim().toLowerCase();
    setSendingCode(true);
    try {
      await forgotPassword(email);
      setCodeSentNote("If that email is registered, a verification code was sent.");
    } catch (err) {
      const apiErr = normalizeApiError(err);
      if (apiErr.code === "rate_limited") {
        setFormError("Too many attempts. Try again later.");
      } else if (apiErr.code === "invalid_input") {
        setFormError(apiErr.message || "Enter a valid email address.");
      } else {
        setFormError(apiErr.message || "Could not send code. Try again.");
      }
    } finally {
      setSendingCode(false);
    }
  };

  const onSubmit = handleSubmit(async (values) => {
    setFormError(null);
    setSubmitting(true);
    try {
      await confirmPasswordReset(
        values.email.trim().toLowerCase(),
        values.code.trim(),
      );
      setDone(true);
    } catch (err) {
      const apiErr = normalizeApiError(err);
      if (apiErr.code === "invalid_code") {
        setFormError("Invalid or expired verification code.");
      } else if (apiErr.code === "rate_limited") {
        setFormError("Too many attempts. Try again later.");
      } else if (apiErr.code === "unavailable") {
        setFormError(
          "Reset could not be completed. If you already used this code, try signing in or request a new code.",
        );
      } else if (apiErr.code === "invalid_input") {
        setFormError(apiErr.message || "Invalid email or code.");
      } else {
        setFormError(apiErr.message || "Reset failed. Try again.");
      }
    } finally {
      setSubmitting(false);
    }
  });

  if (done) {
    return (
      <div>
        <h1 className="font-display text-2xl font-semibold tracking-tight text-glitch-text sm:text-3xl">
          Check your email
        </h1>
        <p className="mt-2 text-sm leading-relaxed text-glitch-muted sm:text-base">
          We sent a temporary password to your inbox. Use it to sign in, then
          change your password later when that option is available.
        </p>
        <p className="mt-8 text-center text-sm text-glitch-muted">
          <Link
            href="/login"
            className={cn(
              buttonVariants({ variant: "link" }),
              "h-auto p-0 text-glitch-accent",
            )}
          >
            Back to sign in
          </Link>
        </p>
      </div>
    );
  }

  return (
    <div>
      <h1 className="font-display text-2xl font-semibold tracking-tight text-glitch-text sm:text-3xl">
        Forgot password
      </h1>
      <p className="mt-2 text-sm leading-relaxed text-glitch-muted sm:text-base">
        Enter your email, request a code, then submit the code. We will email
        you a temporary password.
      </p>

      <form onSubmit={onSubmit} className="mt-8 space-y-5" noValidate>
        <div className="space-y-2">
          <Label htmlFor="forgot-email" className="text-glitch-text">
            Email address
          </Label>
          <div className="flex gap-2">
            <Input
              id="forgot-email"
              type="email"
              autoComplete="email"
              placeholder="you@example.com"
              aria-invalid={!!errors.email}
              className="h-11 flex-1 border-glitch-border bg-glitch-surface text-glitch-text placeholder:text-glitch-muted"
              {...register("email")}
            />
            <Button
              type="button"
              variant="outline"
              disabled={sendingCode}
              onClick={() => void onSendCode()}
              className="h-11 shrink-0 border-glitch-border bg-glitch-surface text-glitch-text hover:bg-glitch-surface/80"
            >
              {sendingCode ? "Sending…" : "Send code"}
            </Button>
          </div>
          {errors.email?.message ? (
            <p className="text-sm text-destructive" role="alert">
              {errors.email.message}
            </p>
          ) : null}
          {codeSentNote ? (
            <p className="text-sm text-glitch-muted" role="status">
              {codeSentNote}
            </p>
          ) : null}
        </div>

        <div className="space-y-2">
          <Label htmlFor="forgot-code" className="text-glitch-text">
            Verification code
          </Label>
          <Input
            id="forgot-code"
            inputMode="numeric"
            autoComplete="one-time-code"
            placeholder="6-digit code"
            aria-invalid={!!errors.code}
            className="h-11 border-glitch-border bg-glitch-surface text-glitch-text placeholder:text-glitch-muted"
            {...register("code")}
          />
          {errors.code?.message ? (
            <p className="text-sm text-destructive" role="alert">
              {errors.code.message}
            </p>
          ) : null}
        </div>

        {formError ? (
          <p className="text-sm text-destructive" role="alert">
            {formError}
          </p>
        ) : null}

        <Button
          type="submit"
          disabled={submitting}
          className="h-11 w-full bg-glitch-accent text-glitch-bg hover:bg-glitch-accent/90"
        >
          {submitting ? "Submitting…" : "Submit"}
        </Button>
      </form>

      <p className="mt-8 text-center text-sm text-glitch-muted">
        Remembered it?{" "}
        <Link
          href="/login"
          className={cn(
            buttonVariants({ variant: "link" }),
            "h-auto p-0 text-glitch-accent",
          )}
        >
          Sign in
        </Link>
      </p>
    </div>
  );
}
