"use client";

import { zodResolver } from "@hookform/resolvers/zod";
import { AnimatePresence, motion, useReducedMotion } from "motion/react";
import { Eye, EyeOff } from "lucide-react";
import { signIn } from "next-auth/react";
import Link from "next/link";
import { useEffect, useId, useRef, useState } from "react";
import { useForm } from "react-hook-form";

import { Button, buttonVariants } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import {
  loginFailureMessage,
  loginWithPassword,
} from "@/lib/api/login";
import {
  loginFormSchema,
  type LoginFormValues,
} from "@/lib/validations/auth";
import { cn } from "@/lib/utils";

function GitHubIcon({ className }: { className?: string }) {
  return (
    <svg
      viewBox="0 0 24 24"
      aria-hidden
      className={className}
      fill="currentColor"
    >
      <path d="M12 2C6.477 2 2 6.484 2 12.017c0 4.425 2.865 8.18 6.839 9.504.5.092.682-.217.682-.483 0-.237-.008-.868-.013-1.703-2.782.605-3.369-1.343-3.369-1.343-.454-1.158-1.11-1.466-1.11-1.466-.908-.62.069-.608.069-.608 1.003.07 1.531 1.032 1.531 1.032.892 1.53 2.341 1.088 2.91.832.092-.647.35-1.088.636-1.338-2.22-.253-4.555-1.113-4.555-4.951 0-1.093.39-1.988 1.029-2.688-.103-.253-.446-1.272.098-2.65 0 0 .84-.27 2.75 1.026A9.564 9.564 0 0 1 12 6.844a9.59 9.59 0 0 1 2.504.337c1.909-1.296 2.747-1.027 2.747-1.027.546 1.379.202 2.398.1 2.651.64.7 1.028 1.595 1.028 2.688 0 3.848-2.339 4.695-4.566 4.943.359.309.678.92.678 1.855 0 1.338-.012 2.419-.012 2.747 0 .268.18.58.688.482A10.02 10.02 0 0 0 22 12.017C22 6.484 17.522 2 12 2z" />
    </svg>
  );
}

function GoogleIcon({ className }: { className?: string }) {
  return (
    <svg viewBox="0 0 24 24" aria-hidden className={className}>
      <path
        fill="#EA4335"
        d="M12 10.2v3.6h5.1c-.2 1.2-1.5 3.6-5.1 3.6-3.1 0-5.6-2.5-5.6-5.6S8.9 6.2 12 6.2c1.8 0 3 .7 3.7 1.4l2.5-2.4C16.7 3.7 14.5 2.7 12 2.7 6.9 2.7 2.7 6.9 2.7 12S6.9 21.3 12 21.3c5.5 0 9.1-3.9 9.1-9.3 0-.6-.1-1.1-.2-1.6H12z"
      />
      <path
        fill="#34A853"
        d="M3.9 7.4l3 2.2C7.7 7.4 9.7 6.2 12 6.2c1.8 0 3 .7 3.7 1.4l2.5-2.4C16.7 3.7 14.5 2.7 12 2.7 8.4 2.7 5.3 4.7 3.9 7.4z"
      />
      <path
        fill="#4A90E2"
        d="M12 21.3c2.4 0 4.5-.8 6-2.2l-2.8-2.2c-.8.5-1.8.9-3.2.9-3.5 0-6.4-2.4-7.5-5.6l-3 2.3c1.5 3 4.6 4.8 10.5 4.8z"
      />
      <path
        fill="#FBBC05"
        d="M4.5 14.2c-.2-.6-.4-1.3-.4-2.2s.1-1.6.4-2.2l-3-2.3C1.2 8.7.9 10.3.9 12s.3 3.3.9 4.7l2.7-2.5z"
      />
    </svg>
  );
}

/**
 * Four corner brackets only — short rounded L-shapes at each corner,
 * never a full rectangular border. Driven by CSS group-hover + open state.
 */
function CornerBrackets({ open }: { open: boolean }) {
  const base =
    "absolute size-3.5 border-glitch-accent transition-all duration-300 ease-[cubic-bezier(0.22,1,0.36,1)]";
  return (
    <span className="pointer-events-none absolute -inset-px" aria-hidden>
      <span
        className={cn(
          base,
          "top-0 left-0 rounded-tl-lg border-t-2 border-l-2",
          open
            ? "translate-x-0 translate-y-0 opacity-100"
            : "translate-x-1.5 translate-y-1.5 opacity-0 group-hover/email-cta:translate-x-0 group-hover/email-cta:translate-y-0 group-hover/email-cta:opacity-100 group-focus-within/email-cta:translate-x-0 group-focus-within/email-cta:translate-y-0 group-focus-within/email-cta:opacity-100",
        )}
      />
      <span
        className={cn(
          base,
          "top-0 right-0 rounded-tr-lg border-t-2 border-r-2",
          open
            ? "translate-x-0 translate-y-0 opacity-100"
            : "-translate-x-1.5 translate-y-1.5 opacity-0 group-hover/email-cta:translate-x-0 group-hover/email-cta:translate-y-0 group-hover/email-cta:opacity-100 group-focus-within/email-cta:translate-x-0 group-focus-within/email-cta:translate-y-0 group-focus-within/email-cta:opacity-100",
        )}
      />
      <span
        className={cn(
          base,
          "bottom-0 left-0 rounded-bl-lg border-b-2 border-l-2",
          open
            ? "translate-x-0 translate-y-0 opacity-100"
            : "translate-x-1.5 -translate-y-1.5 opacity-0 group-hover/email-cta:translate-x-0 group-hover/email-cta:translate-y-0 group-hover/email-cta:opacity-100 group-focus-within/email-cta:translate-x-0 group-focus-within/email-cta:translate-y-0 group-focus-within/email-cta:opacity-100",
        )}
      />
      <span
        className={cn(
          base,
          "right-0 bottom-0 rounded-br-lg border-r-2 border-b-2",
          open
            ? "translate-x-0 translate-y-0 opacity-100"
            : "-translate-x-1.5 -translate-y-1.5 opacity-0 group-hover/email-cta:translate-x-0 group-hover/email-cta:translate-y-0 group-hover/email-cta:opacity-100 group-focus-within/email-cta:translate-x-0 group-focus-within/email-cta:translate-y-0 group-focus-within/email-cta:opacity-100",
        )}
      />
    </span>
  );
}

export function LoginForm() {
  const reduced = useReducedMotion();
  const emailPanelId = useId();
  const emailInputRef = useRef<HTMLInputElement | null>(null);
  const [emailOpen, setEmailOpen] = useState(false);
  const [showPassword, setShowPassword] = useState(false);
  const [providerNote, setProviderNote] = useState<string | null>(null);
  const [submitNote, setSubmitNote] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);

  const {
    register,
    handleSubmit,
    clearErrors,
    formState: { errors },
  } = useForm<LoginFormValues>({
    resolver: zodResolver(loginFormSchema),
    defaultValues: { email: "", password: "" },
    // Only after Sign In — never on open, blur, or while typing.
    mode: "onSubmit",
    reValidateMode: "onSubmit",
  });

  const { ref: emailRegisterRef, ...emailRegisterRest } = register("email");

  useEffect(() => {
    if (!emailOpen) return;
    clearErrors();
    const t = window.setTimeout(() => emailInputRef.current?.focus(), 180);
    return () => window.clearTimeout(t);
  }, [emailOpen, clearErrors]);

  const onSocialUnavailable = (provider: "GitHub" | "Google") => {
    setSubmitNote(null);
    setProviderNote(`${provider} is not connected yet.`);
  };

  const onSubmit = handleSubmit(async (values) => {
    setProviderNote(null);
    setSubmitNote(null);
    setSubmitting(true);
    try {
      const result = await loginWithPassword({
        email: values.email.trim(),
        password: values.password,
      });
      if (!result.ok) {
        setSubmitNote(loginFailureMessage(result.reason));
        return;
      }
      // Full navigation so middleware sees the new session cookie (chunked JWT).
      const dest = result.onboardingCompleted ? "/app" : "/onboarding";
      window.location.assign(dest);
    } catch {
      setSubmitNote(loginFailureMessage("unavailable"));
    } finally {
      setSubmitting(false);
    }
  });

  const openEmail = () => {
    if (emailOpen) return;
    clearErrors();
    setEmailOpen(true);
    setSubmitNote(null);
    setProviderNote(null);
  };

  /** Always type=button — flipping to submit on the same click would validate empty fields. */
  const onEmailCtaClick = () => {
    if (!emailOpen) {
      openEmail();
      return;
    }
    void onSubmit();
  };

  return (
    <div>
      <h1 className="font-display text-2xl font-semibold tracking-tight text-glitch-text sm:text-3xl">
        Welcome back
      </h1>
      <p className="mt-2 text-sm leading-relaxed text-glitch-muted sm:text-base">
        Sign in to pick up where you left off.
      </p>

      <div className="mt-8 flex flex-col gap-3">
        <Button
          type="button"
          className="h-11 w-full justify-center gap-2"
          onClick={() => void signIn("cognito", { callbackUrl: "/app" })}
        >
          Continue with Cognito
        </Button>
        <Button
          type="button"
          variant="outline"
          className="h-11 w-full justify-center gap-2 border-glitch-border bg-glitch-surface text-glitch-text hover:bg-glitch-surface/80"
          onClick={() => onSocialUnavailable("GitHub")}
        >
          <GitHubIcon className="size-4" />
          Continue with GitHub
        </Button>
        <Button
          type="button"
          variant="outline"
          className="h-11 w-full justify-center gap-2 border-glitch-border bg-glitch-surface text-glitch-text hover:bg-glitch-surface/80"
          onClick={() => onSocialUnavailable("Google")}
        >
          <GoogleIcon className="size-4" />
          Continue with Google
        </Button>
      </div>

      {providerNote ? (
        <p className="mt-3 text-sm text-glitch-muted" role="status">
          {providerNote}
        </p>
      ) : null}

      <div className="my-6 flex items-center gap-3" aria-hidden>
        <div className="h-px flex-1 bg-glitch-border" />
        <span className="text-xs text-glitch-muted">or</span>
        <div className="h-px flex-1 bg-glitch-border" />
      </div>

      <form onSubmit={onSubmit} className="relative" noValidate>
        {/* Fields slide up above the CTA */}
        <AnimatePresence initial={false}>
          {emailOpen ? (
            <motion.div
              id={emailPanelId}
              key="email-fields"
              initial={
                reduced ? false : { height: 0, opacity: 0, y: 36 }
              }
              animate={{ height: "auto", opacity: 1, y: 0 }}
              exit={
                reduced ? undefined : { height: 0, opacity: 0, y: 24 }
              }
              transition={{
                height: { duration: 0.42, ease: [0.22, 1, 0.36, 1] },
                opacity: { duration: 0.28, ease: "easeOut" },
                y: { duration: 0.42, ease: [0.22, 1, 0.36, 1] },
              }}
              className="overflow-hidden"
            >
              <div className="mb-4 space-y-4">
                <motion.div
                  className="space-y-2"
                  initial={reduced ? false : { opacity: 0, y: 16 }}
                  animate={{ opacity: 1, y: 0 }}
                  transition={{ delay: 0.06, duration: 0.3, ease: "easeOut" }}
                >
                  <Label htmlFor="login-email" className="text-glitch-text">
                    Email address
                  </Label>
                  <Input
                    id="login-email"
                    type="email"
                    autoComplete="email"
                    placeholder="you@example.com"
                    aria-invalid={!!errors.email}
                    className="h-11 border-glitch-border bg-glitch-surface text-glitch-text placeholder:text-glitch-muted"
                    {...emailRegisterRest}
                    ref={(el) => {
                      emailRegisterRef(el);
                      emailInputRef.current = el;
                    }}
                  />
                  {errors.email?.message ? (
                    <p className="text-sm text-destructive" role="alert">
                      {errors.email.message}
                    </p>
                  ) : null}
                </motion.div>

                <motion.div
                  className="space-y-2"
                  initial={reduced ? false : { opacity: 0, y: 16 }}
                  animate={{ opacity: 1, y: 0 }}
                  transition={{ delay: 0.12, duration: 0.3, ease: "easeOut" }}
                >
                  <Label htmlFor="login-password" className="text-glitch-text">
                    Password
                  </Label>
                  <div className="relative">
                    <Input
                      id="login-password"
                      type={showPassword ? "text" : "password"}
                      autoComplete="current-password"
                      aria-invalid={!!errors.password}
                      className="h-11 border-glitch-border bg-glitch-surface pr-10 text-glitch-text"
                      {...register("password")}
                    />
                    <button
                      type="button"
                      onClick={() => setShowPassword((v) => !v)}
                      className="absolute top-1/2 right-2.5 -translate-y-1/2 rounded p-1 text-glitch-muted hover:text-glitch-text focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-glitch-accent"
                      aria-label={
                        showPassword ? "Hide password" : "Show password"
                      }
                    >
                      {showPassword ? (
                        <EyeOff className="size-4" />
                      ) : (
                        <Eye className="size-4" />
                      )}
                    </button>
                  </div>
                  {errors.password?.message ? (
                    <p className="text-sm text-destructive" role="alert">
                      {errors.password.message}
                    </p>
                  ) : null}
                  <p className="text-right text-sm">
                    <Link
                      href="/forgot-password"
                      className={cn(
                        buttonVariants({ variant: "link" }),
                        "h-auto p-0 text-glitch-accent",
                      )}
                    >
                      Forgot password?
                    </Link>
                  </p>
                </motion.div>

                {submitNote ? (
                  <p className="text-sm text-glitch-muted" role="status">
                    {submitNote}
                  </p>
                ) : null}
              </div>
            </motion.div>
          ) : null}
        </AnimatePresence>

        <div className="group/email-cta relative">
          <CornerBrackets open={emailOpen} />
          <motion.button
            type="button"
            disabled={submitting}
            aria-busy={submitting}
            aria-expanded={emailOpen}
            aria-controls={emailOpen ? emailPanelId : undefined}
            onClick={onEmailCtaClick}
            whileHover={
              reduced
                ? undefined
                : emailOpen
                  ? { scale: 1.015 }
                  : { scale: 1.02 }
            }
            whileTap={reduced ? undefined : { scale: 0.98 }}
            transition={{ type: "spring", stiffness: 460, damping: 30 }}
            className={cn(
              "relative z-10 flex h-11 w-full items-center justify-center rounded-lg text-sm font-medium outline-none select-none",
              "border border-transparent bg-transparent text-glitch-text",
              "transition-[background-color,color,box-shadow,border-color] duration-300 ease-[cubic-bezier(0.22,1,0.36,1)]",
              "focus-visible:ring-2 focus-visible:ring-glitch-accent focus-visible:ring-offset-2 focus-visible:ring-offset-glitch-bg",
              emailOpen
                ? "bg-glitch-accent text-glitch-bg shadow-[0_0_24px_-6px_rgba(126,182,255,0.55)] hover:bg-glitch-accent/90"
                : "hover:bg-glitch-accent/12 hover:text-glitch-accent",
            )}
          >
            <span className="relative inline-grid h-5 place-items-center overflow-hidden">
              <AnimatePresence mode="wait" initial={false}>
                <motion.span
                  key={emailOpen ? "signin" : "continue"}
                  initial={reduced ? false : { y: 12, opacity: 0, filter: "blur(4px)" }}
                  animate={{ y: 0, opacity: 1, filter: "blur(0px)" }}
                  exit={
                    reduced
                      ? undefined
                      : { y: -12, opacity: 0, filter: "blur(4px)" }
                  }
                  transition={{ duration: 0.24, ease: [0.22, 1, 0.36, 1] }}
                  className="col-start-1 row-start-1"
                >
                  {emailOpen
                    ? submitting
                      ? "Signing in…"
                      : "Sign In"
                    : "Continue with Email"}
                </motion.span>
              </AnimatePresence>
            </span>
          </motion.button>
        </div>
      </form>

      <p className="mt-8 text-center text-sm text-glitch-muted">
        Need an account?{" "}
        <Link
          href="/register"
          className={cn(
            buttonVariants({ variant: "link" }),
            "h-auto p-0 text-glitch-accent",
          )}
        >
          Get started
        </Link>
      </p>
    </div>
  );
}
