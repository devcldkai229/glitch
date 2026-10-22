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
import {
  registerFormSchema,
  type RegisterFormValues,
} from "@/lib/validations/auth";
import { cn } from "@/lib/utils";
import { useAuthPreviewStore } from "@/stores/auth-preview-store";

export function RegisterForm() {
  const router = useRouter();
  const setPreviewEmail = useAuthPreviewStore((s) => s.setPreviewEmail);
  const [showPassword, setShowPassword] = useState(false);
  const [showConfirm, setShowConfirm] = useState(false);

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

  const onPreviewContinue = handleSubmit((values) => {
    // Frontend preview only — does not register with Cognito.
    setPreviewEmail(values.email);
    router.push("/verify-email");
  });

  return (
    <div>
      <h1 className="font-display text-2xl font-semibold tracking-tight text-glitch-text sm:text-3xl">
        Create your GLITCH account.
      </h1>
      <p className="mt-2 text-sm leading-relaxed text-glitch-muted sm:text-base">
        One account. A world of communities to explore.
      </p>

      <form
        onSubmit={onPreviewContinue}
        className="mt-8 space-y-5"
        noValidate
      >
        <div className="space-y-2">
          <Label htmlFor="email" className="text-glitch-text">
            Email address
          </Label>
          <Input
            id="email"
            type="email"
            autoComplete="email"
            placeholder="you@example.com"
            aria-invalid={!!errors.email}
            className="h-11 border-glitch-border bg-glitch-surface text-glitch-text placeholder:text-glitch-muted"
            {...register("email")}
          />
          {errors.email && (
            <p className="text-sm text-destructive" role="alert">
              {errors.email.message}
            </p>
          )}
        </div>

        <div className="space-y-2">
          <Label htmlFor="password" className="text-glitch-text">
            Password
          </Label>
          <div className="relative">
            <Input
              id="password"
              type={showPassword ? "text" : "password"}
              autoComplete="new-password"
              aria-invalid={!!errors.password}
              className="h-11 border-glitch-border bg-glitch-surface pr-10 text-glitch-text"
              {...register("password")}
            />
            <button
              type="button"
              onClick={() => setShowPassword((v) => !v)}
              className="absolute top-1/2 right-2.5 -translate-y-1/2 rounded p-1 text-glitch-muted hover:text-glitch-text focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-glitch-accent"
              aria-label={showPassword ? "Hide password" : "Show password"}
            >
              {showPassword ? (
                <EyeOff className="size-4" />
              ) : (
                <Eye className="size-4" />
              )}
            </button>
          </div>
          <p className="text-xs text-glitch-muted">
            At least 8 characters. Final Cognito policy applies when wired.
          </p>
          {errors.password && (
            <p className="text-sm text-destructive" role="alert">
              {errors.password.message}
            </p>
          )}
        </div>

        <div className="space-y-2">
          <Label htmlFor="confirmPassword" className="text-glitch-text">
            Confirm password
          </Label>
          <div className="relative">
            <Input
              id="confirmPassword"
              type={showConfirm ? "text" : "password"}
              autoComplete="new-password"
              aria-invalid={!!errors.confirmPassword}
              className="h-11 border-glitch-border bg-glitch-surface pr-10 text-glitch-text"
              {...register("confirmPassword")}
            />
            <button
              type="button"
              onClick={() => setShowConfirm((v) => !v)}
              className="absolute top-1/2 right-2.5 -translate-y-1/2 rounded p-1 text-glitch-muted hover:text-glitch-text focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-glitch-accent"
              aria-label={
                showConfirm ? "Hide confirm password" : "Show confirm password"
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
              {errors.confirmPassword.message}
            </p>
          )}
        </div>

        <Button type="submit" className="h-11 w-full">
          Preview next screen →
        </Button>
        <p className="text-center text-xs text-glitch-muted">
          UI preview only — does not create a Cognito account.
        </p>
      </form>

      <p className="mt-8 text-center text-sm text-glitch-muted">
        Already have an account?{" "}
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
