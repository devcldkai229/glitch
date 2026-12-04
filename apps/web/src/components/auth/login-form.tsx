"use client";

import { zodResolver } from "@hookform/resolvers/zod";
import { AnimatePresence, motion, useReducedMotion } from "motion/react";
import { Eye, EyeOff } from "lucide-react";
import Link from "next/link";
import { useEffect, useId, useRef, useState, useSyncExternalStore } from "react";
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
import { safeReturnPath } from "@/lib/auth/return-path";
import { useT } from "@/i18n/provider";

/** Google's "G" mark (brand colours, as Google's sign-in guidelines ask). */
function GoogleIcon({ className }: { className?: string }) {
  return (
    <svg viewBox="0 0 48 48" className={className} aria-hidden focusable="false">
      <path fill="#EA4335" d="M24 9.5c3.54 0 6.71 1.22 9.21 3.6l6.85-6.85C35.9 2.38 30.47 0 24 0 14.62 0 6.51 5.38 2.56 13.22l7.98 6.19C12.43 13.72 17.74 9.5 24 9.5z" />
      <path fill="#4285F4" d="M46.98 24.55c0-1.57-.15-3.09-.38-4.55H24v9.02h12.94c-.58 2.96-2.26 5.48-4.78 7.18l7.73 6c4.51-4.18 7.09-10.36 7.09-17.65z" />
      <path fill="#FBBC05" d="M10.53 28.59c-.48-1.45-.76-2.99-.76-4.59s.27-3.14.76-4.59l-7.98-6.19C.92 16.46 0 20.12 0 24c0 3.88.92 7.54 2.56 10.78l7.97-6.19z" />
      <path fill="#34A853" d="M24 48c6.48 0 11.93-2.13 15.89-5.81l-7.73-6c-2.15 1.45-4.92 2.3-8.16 2.3-6.26 0-11.57-4.22-13.47-9.91l-7.98 6.19C6.51 42.62 14.62 48 24 48z" />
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

const noSubscribe = () => () => {};

export function LoginForm() {
  const t = useT();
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

  // Errors handed back by the Google flow or a step-up request (?error=…).
  // Read from the URL on the client only (null during SSR, no mismatch).
  const urlError = useSyncExternalStore(
    noSubscribe,
    () => new URLSearchParams(window.location.search).get("error"),
    () => null,
  );
  const urlNote =
    urlError === "oauth_failed"
      ? t("auth.errors.oauthFailed")
      : urlError === "reauth"
        ? t("auth.errors.reauthRequired")
        : urlError === "rate_limited" || urlError === "unavailable"
          ? loginFailureMessage(urlError)
          : null;
  const note = providerNote ?? urlNote;

  useEffect(() => {
    if (!emailOpen) return;
    clearErrors();
    const t = window.setTimeout(() => emailInputRef.current?.focus(), 180);
    return () => window.clearTimeout(t);
  }, [emailOpen, clearErrors]);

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
      const back = safeReturnPath(new URLSearchParams(window.location.search).get("callbackUrl"));
      const dest = result.onboardingCompleted ? (back ?? "/app") : "/onboarding";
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
        {t("auth.login.title")}
      </h1>
      <p className="mt-2 text-sm leading-relaxed text-glitch-muted sm:text-base">
        {t("auth.login.subtitle")}
      </p>

      <div className="mt-8 flex flex-col gap-3">
        <Button
          type="button"
          variant="outline"
          className="h-11 w-full justify-center gap-2.5 border-glitch-border bg-glitch-surface text-glitch-text hover:bg-glitch-surface-2"
          // Full navigation: the BFF binds the flow to this browser, then
          // Identity runs the Google code + PKCE flow (GL-ADR-071).
          // eslint-disable-next-line @next/next/no-location-assign-relative-destination -- a route handler, not a page: it must be a full navigation
          onClick={() => window.location.assign("/api/auth/oauth/google")}
          data-testid="login-google"
        >
          <GoogleIcon className="size-[18px]" />
          {t("auth.login.google")}
        </Button>
      </div>

      {note ? (
        <p className="mt-3 text-sm text-glitch-muted" role="status">
          {note}
        </p>
      ) : null}

      <div className="my-6 flex items-center gap-3" aria-hidden>
        <div className="h-px flex-1 bg-glitch-border" />
        <span className="text-xs text-glitch-muted">{t("misc.or")}</span>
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
                    {t("auth.email")}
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
                      {t(errors.email.message ?? "")}
                    </p>
                  ) : null}
                </motion.div>

                <motion.div
                  className="space-y-2"
                  initial={reduced ? false : { opacity: 0, y: 16 }}
                  animate={{ opacity: 1, y: 0 }}
                  transition={{ delay: 0.12, duration: 0.3, ease: "easeOut" }}
                >
                  <Label htmlFor="login-password" className="text-glitch-text">{t("auth.password")}</Label>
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
                        showPassword ? t("auth.hidePassword") : t("auth.showPassword")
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
                      {t(errors.password.message ?? "")}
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
                      {t("auth.login.forgot")}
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
                      ? t("auth.login.signingIn")
                      : t("auth.login.signIn")
                    : t("auth.login.continueEmail")}
                </motion.span>
              </AnimatePresence>
            </span>
          </motion.button>
        </div>
      </form>

      <p className="mt-8 text-center text-sm text-glitch-muted">
        {t("auth.login.noAccount")}{" "}
        <Link
          href="/register"
          className={cn(
            buttonVariants({ variant: "link" }),
            "h-auto p-0 text-glitch-accent",
          )}
        >
          {t("auth.login.getStarted")}
        </Link>
      </p>
    </div>
  );
}
