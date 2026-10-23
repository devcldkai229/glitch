"use client";

import Link from "next/link";

import { InterestsStep } from "@/components/onboarding/interests-step";

/**
 * Unauthenticated UI preview for Interest Archive redesign.
 * Production onboarding remains behind NextAuth middleware at /onboarding.
 */
export default function InterestArchivePreviewPage() {
  return (
    <div className="relative min-h-svh overflow-hidden bg-glitch-bg text-glitch-text">
      <div
        className="pointer-events-none absolute inset-0"
        aria-hidden
        style={{
          background:
            "radial-gradient(ellipse 80% 55% at 50% 42%, rgba(255,236,210,0.07) 0%, transparent 58%), linear-gradient(180deg, #0a0b0d 0%, #12151a 45%, #0a0b0d 100%)",
        }}
      />
      <div className="relative z-10 mx-auto flex h-svh w-full max-w-[90rem] flex-col px-4 py-3 sm:px-6 sm:py-4 lg:px-8">
        <header className="mb-1.5 flex shrink-0 items-center justify-between gap-4">
          <Link
            href="/"
            className="font-display text-xl font-semibold tracking-tight focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-glitch-accent"
          >
            GLITCH
          </Link>
          <p className="font-sans text-[0.7rem] tracking-[0.14em] text-glitch-muted sm:text-xs">
            02 / 03 — FIND YOUR INTERESTS
          </p>
        </header>
        <div className="relative mt-1 flex min-h-0 flex-1 flex-col">
          <InterestsStep />
        </div>
      </div>
    </div>
  );
}
