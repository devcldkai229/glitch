"use client";

import { zodResolver } from "@hookform/resolvers/zod";
import { Eye, EyeOff } from "lucide-react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useState } from "react";
import { useForm } from "react-hook-form";

import { Button, buttonVariants } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { registerAccount } from "@/lib/api/identity";
import { normalizeApiError } from "@/lib/api/errors";
import {
  registerFormSchema,
  type RegisterFormValues,
} from "@/lib/validations/auth";
import { cn } from "@/lib/utils";
import { useAuthPreviewStore } from "@/stores/auth-preview-store";
import { useT } from "@/i18n/provider";

export function RegisterForm() {
  const t = useT();
  const router = useRouter();
  const setPreviewEmail = useAuthPreviewStore((s) => s.setPreviewEmail);
  const [showPassword, setShowPassword] = useState(false);
  const [showConfirm, setShowConfirm] = useState(false);
  const [submitting, setSubmitting] = useState(false);
  const [formError, setFormError] = useState<string | null>(null);

  const {
    register,
    handleSubmit,
    formState: { errors },
  } = useForm<RegisterFormValues>({
    resolver: zodResolver(registerFormSchema),
    defaultValues: {
      email: "",
      password: "",
      confirmPassword: "",
    },
  });

  const onSubmit = handleSubmit(async (values) => {
    setFormError(null);
    setSubmitting(true);
    try {
      const res = await registerAccount(values.email, values.password);
      setPreviewEmail(values.email, res.verification_ticket ?? null);
      router.push("/verify-email");
    } catch (err) {
      const apiErr = normalizeApiError(err);
      if (apiErr.code === "email_taken") {
        setFormError(t("auth.register.exists"));
      } else if (apiErr.code === "invalid_input") {
        setFormError(t("auth.errors.invalidCredentials"));
      } else if (apiErr.code === "rate_limited") {
        setFormError(t("auth.errors.rateLimited"));
      } else {
        setFormError(t("auth.register.failed"));
      }
    } finally {
      setSubmitting(false);
    }
  });

  return (
    <div>
      <h1 className="font-display text-2xl font-semibold tracking-tight text-glitch-text sm:text-3xl">
        {t("auth.register.title")}
      </h1>
      <p className="mt-2 text-sm leading-relaxed text-glitch-muted sm:text-base">
        {t("auth.register.subtitle")}
      </p>

      <form onSubmit={onSubmit} className="mt-8 space-y-5" noValidate>
        <div className="space-y-2">
          <Label htmlFor="email" className="text-glitch-text">
            {t("auth.email")}
          </Label>
          <Input
            id="email"
            type="email"
            autoComplete="email"
            placeholder="you@example.com"
            aria-invalid={!!errors.email}
            disabled={submitting}
            className="h-11 border-glitch-border bg-glitch-surface text-glitch-text placeholder:text-glitch-muted"
            {...register("email")}
          />
          {errors.email && (
            <p className="text-sm text-destructive" role="alert">
              {t(errors.email.message ?? "")}
            </p>
          )}
        </div>

        <div className="space-y-2">
          <Label htmlFor="password" className="text-glitch-text">
            {t("auth.password")}
          </Label>
          <div className="relative">
            <Input
              id="password"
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
              {showPassword ? (
                <EyeOff className="size-4" />
              ) : (
                <Eye className="size-4" />
              )}
            </button>
          </div>
          <p className="text-xs text-glitch-muted">
            {t("auth.register.passwordHint")}
          </p>
          {errors.password && (
            <p className="text-sm text-destructive" role="alert">
              {t(errors.password.message ?? "")}
            </p>
          )}
        </div>

        <div className="space-y-2">
          <Label htmlFor="confirmPassword" className="text-glitch-text">
            {t("auth.confirmPassword")}
          </Label>
          <div className="relative">
            <Input
              id="confirmPassword"
              type={showConfirm ? "text" : "password"}
              autoComplete="new-password"
              aria-invalid={!!errors.confirmPassword}
              disabled={submitting}
              className="h-11 border-glitch-border bg-glitch-surface pr-10 text-glitch-text"
              {...register("confirmPassword")}
            />
            <button
              type="button"
              onClick={() => setShowConfirm((v) => !v)}
              className="absolute top-1/2 right-2.5 -translate-y-1/2 rounded p-1 text-glitch-muted hover:text-glitch-text focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-glitch-accent"
              aria-label={
                showConfirm ? t("auth.hideConfirm") : t("auth.showConfirm")
              }
            >
              {showConfirm ? (
                <EyeOff className="size-4" />
              ) : (
                <Eye className="size-4" />
              )}
            </button>
          </div>
          {errors.confirmPassword && (
            <p className="text-sm text-destructive" role="alert">
              {t(errors.confirmPassword.message ?? "")}
            </p>
          )}
        </div>

        {formError && (
          <p className="text-sm text-destructive" role="alert">
            {formError}
          </p>
        )}

        <Button type="submit" className="h-11 w-full" disabled={submitting}>
          {submitting ? t("auth.register.submitting") : `${t("auth.register.submit")} →`}
        </Button>
      </form>

      <p className="mt-8 text-center text-sm text-glitch-muted">
        {t("auth.register.haveAccount")}{" "}
        <Link
          href="/login"
          className={cn(
            buttonVariants({ variant: "link" }),
            "h-auto p-0 text-glitch-accent",
          )}
        >
          {t("auth.register.signIn")}
        </Link>
      </p>
    </div>
  );
}
