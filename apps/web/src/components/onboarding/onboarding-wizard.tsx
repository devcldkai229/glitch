"use client";

import Link from "next/link";
import { AnimatePresence, motion, useReducedMotion } from "motion/react";

import { IdentityStep } from "@/components/onboarding/identity-step";
import { InterestsStep } from "@/components/onboarding/interests-step";
import { OnboardingProgress } from "@/components/onboarding/onboarding-progress";
import { ProfileSummaryStep } from "@/components/onboarding/profile-summary-step";
import { useOnboardingStore } from "@/stores/onboarding-store";
import { cn } from "@/lib/utils";
import { useT } from "@/i18n/provider";

export function OnboardingWizard() {
  const t = useT();
  const reduced = useReducedMotion();
  const currentStep = useOnboardingStore((s) => s.currentStep);
  const direction = useOnboardingStore((s) => s.direction);
  const isInterests = currentStep === 2;

  return (
    <div
      className={cn(
        "relative min-h-svh bg-glitch-bg text-glitch-text",
        isInterests ? "overflow-hidden" : "overflow-hidden",
      )}
    >
      {!isInterests ? (
        <div
          className="pointer-events-none absolute inset-0 opacity-30"
          aria-hidden
        >
          <div className="absolute top-0 right-0 h-72 w-72 translate-x-1/4 -translate-y-1/4 rounded-full bg-glitch-accent/10 blur-3xl" />
        </div>
      ) : (
        <div
          className="pointer-events-none absolute inset-0"
          aria-hidden
          style={{
            background:
              "radial-gradient(ellipse 80% 55% at 50% 42%, rgba(255,236,210,0.07) 0%, transparent 58%), linear-gradient(180deg, #0a0b0d 0%, #12151a 45%, #0a0b0d 100%)",
          }}
        />
      )}

      <div
        className={cn(
          "relative z-10 mx-auto flex min-h-svh w-full flex-col",
          isInterests
            ? "h-svh max-w-[90rem] px-4 py-3 sm:px-6 sm:py-4 lg:px-8"
            : "max-w-5xl px-5 py-8 sm:px-8 sm:py-10",
        )}
      >
        <header
          className={cn(
            "flex shrink-0 items-center justify-between gap-4",
            isInterests ? "mb-1.5" : "mb-8",
          )}
        >
          <Link
            href="/"
            className="font-display text-xl font-semibold tracking-tight focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-glitch-accent"
          >
            GLITCH
          </Link>
          {isInterests ? (
            <p className="font-sans text-[0.7rem] tracking-[0.14em] text-glitch-muted sm:text-xs">
              {t("onboarding.interestsBadge")}
            </p>
          ) : (
            <p className="text-xs text-glitch-muted">{t("onboarding.welcome")}</p>
          )}
        </header>

        {!isInterests ? <OnboardingProgress current={currentStep} /> : null}

        <div
          className={cn(
            "relative flex min-h-0 flex-1 flex-col",
            isInterests ? "mt-1" : "mt-10",
          )}
        >
          <AnimatePresence mode="wait" custom={direction}>
            <motion.div
              key={currentStep}
              custom={direction}
              initial={
                reduced
                  ? false
                  : { opacity: 0, x: direction > 0 ? 28 : -28 }
              }
              animate={{ opacity: 1, x: 0 }}
              exit={
                reduced
                  ? undefined
                  : { opacity: 0, x: direction > 0 ? -28 : 28 }
              }
              transition={{ duration: 0.28, ease: "easeOut" }}
              className={cn(isInterests && "flex min-h-0 flex-1 flex-col")}
            >
              {currentStep === 1 && <IdentityStep />}
              {currentStep === 2 && <InterestsStep />}
              {currentStep === 3 && <ProfileSummaryStep />}
            </motion.div>
          </AnimatePresence>
        </div>
      </div>
    </div>
  );
}
