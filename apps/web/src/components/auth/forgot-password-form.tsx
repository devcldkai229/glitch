"use client";

import { zodResolver } from "@hookform/resolvers/zod";
import { Eye, EyeOff } from "lucide-react";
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
import { useT } from "@/i18n/provider";

export function ForgotPasswordForm() {
  const t = useT();
  const [sendingCode, setSendingCode] = useState(false);
  const [submitting, setSubmitting] = useState(false);
  const [codeSentNote, setCodeSentNote] = useState<string | null>(null);
  const [formError, setFormError] = useState<string | null>(null);
  const [done, setDone] = useState(false);
  const [showPassword, setShowPassword] = useState(false);

  const {
    register,
    handleSubmit,
    getValues,
    trigger,
    formState: { errors },
  } = useForm<ForgotPasswordFormValues>({
    resolver: zodResolver(forgotPasswordFormSchema),
    defaultValues: { email: "", code: "", password: "", confirmPassword: "" },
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
      setCodeSentNote(t("auth.forgot.codeSent"));
    } catch (err) {
      const apiErr = normalizeApiError(err);
      if (apiErr.code === "rate_limited") {
        setFormError(t("auth.errors.rateLimited"));
      } else if (apiErr.code === "invalid_input") {
        setFormError(t("auth.validation.email"));
      } else {
        setFormError(t("auth.forgot.sendFailed"));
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
        values.password,
      );
      setDone(true);
    } catch (err) {
      const apiErr = normalizeApiError(err);
      if (apiErr.code === "invalid_code") {
        setFormError(t("auth.forgot.invalidCode"));
      } else if (apiErr.code === "rate_limited") {
        setFormError(t("auth.errors.rateLimited"));
      } else if (apiErr.code === "unavailable") {
        setFormError(
          t("auth.forgot.resetIncomplete"),
        );
      } else if (apiErr.code === "invalid_input") {
        setFormError(t("auth.forgot.invalidEmailOrCode"));
      } else {
        setFormError(t("auth.forgot.failed"));
      }
    } finally {
      setSubmitting(false);
    }
  });

  if (done) {
    return (
      <div>
        <h1 className="font-display text-2xl font-semibold tracking-tight text-glitch-text sm:text-3xl">
          {t("auth.forgot.doneTitle")}
        </h1>
        <p className="mt-2 text-sm leading-relaxed text-glitch-muted sm:text-base">
          {t("auth.forgot.doneBody")}
        </p>
        <p className="mt-8 text-center text-sm text-glitch-muted">
          <Link
            href="/login"
            className={cn(
              buttonVariants({ variant: "link" }),
              "h-auto p-0 text-glitch-accent",
            )}
          >
            {t("auth.forgot.backToSignIn")}
          </Link>
        </p>
      </div>
    );
  }

  return (
    <div>
      <h1 className="font-display text-2xl font-semibold tracking-tight text-glitch-text sm:text-3xl">
        {t("auth.forgot.title")}
      </h1>
      <p className="mt-2 text-sm leading-relaxed text-glitch-muted sm:text-base">
        {t("auth.forgot.subtitle")}
      </p>

      <form onSubmit={onSubmit} className="mt-8 space-y-5" noValidate>
        <div className="space-y-2">
          <Label htmlFor="forgot-email" className="text-glitch-text">
            {t("auth.email")}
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
              {sendingCode ? t("auth.forgot.sending") : t("auth.forgot.sendCode")}
            </Button>
          </div>
          {errors.email?.message ? (
            <p className="text-sm text-destructive" role="alert">
              {t(errors.email.message ?? "")}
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
            {t("auth.forgot.code")}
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
              {t(errors.code.message ?? "")}
            </p>
          ) : null}
        </div>

        <div className="space-y-2">
          <Label htmlFor="forgot-password" className="text-glitch-text">
            {t("auth.forgot.newPassword")}
          </Label>
          <div className="relative">
            <Input
              id="forgot-password"
              type={showPassword ? "text" : "password"}
              autoComplete="new-password"
              aria-invalid={!!errors.password}
              disabled={submitting}
              className="h-11 border-glitch-border bg-glitch-surface pr-10 text-glitch-text"
              {...register("password")}
            />
            <button
              type="button"
              onClick={() => setShowPassword((v) => !v)}
              className="absolute top-1/2 right-2.5 -translate-y-1/2 rounded p-1 text-glitch-muted hover:text-glitch-text focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-glitch-accent"
              aria-label={showPassword ? t("auth.hidePassword") : t("auth.showPassword")}
            >
              {showPassword ? <EyeOff className="size-4" /> : <Eye className="size-4" />}
            </button>
          </div>
          <p className="text-xs text-glitch-muted">{t("auth.register.passwordHint")}</p>
          {errors.password?.message ? (
            <p className="text-sm text-destructive" role="alert">
              {t(errors.password.message)}
            </p>
          ) : null}
        </div>

        <div className="space-y-2">
          <Label htmlFor="forgot-confirm" className="text-glitch-text">
            {t("auth.confirmPassword")}
          </Label>
          <Input
            id="forgot-confirm"
            type={showPassword ? "text" : "password"}
            autoComplete="new-password"
            aria-invalid={!!errors.confirmPassword}
            disabled={submitting}
            className="h-11 border-glitch-border bg-glitch-surface text-glitch-text"
            {...register("confirmPassword")}
          />
          {errors.confirmPassword?.message ? (
            <p className="text-sm text-destructive" role="alert">
              {t(errors.confirmPassword.message)}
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
          {submitting ? t("auth.forgot.submitting") : t("auth.forgot.submit")}
        </Button>
      </form>

      <p className="mt-8 text-center text-sm text-glitch-muted">
        {t("auth.forgot.remembered")}{" "}
        <Link
          href="/login"
          className={cn(
            buttonVariants({ variant: "link" }),
            "h-auto p-0 text-glitch-accent",
          )}
        >
          {t("auth.forgot.signIn")}
        </Link>
      </p>
    </div>
  );
}
