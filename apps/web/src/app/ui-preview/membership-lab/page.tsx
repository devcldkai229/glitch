"use client";

import Link from "next/link";

import { MembershipScenarioLab } from "@/components/subscription/lab/membership-scenario-lab";

/**
 * DEV-only Membership Scenario Lab (promptui3/4).
 * Not linked from app nav — discoverable by URL.
 */
export default function MembershipScenarioLabPage() {
  return (
    <div className="relative flex min-h-svh flex-col overflow-hidden bg-[#0a0b0d] text-glitch-text">
      <div
        className="pointer-events-none absolute inset-0"
        aria-hidden
        style={{
          background:
            "radial-gradient(ellipse 70% 50% at 20% 0%, rgba(255,236,210,0.04) 0%, transparent 55%), linear-gradient(180deg, #0a0b0d 0%, #10131a 50%, #0a0b0d 100%)",
        }}
      />
      <div className="relative z-10 mx-auto flex h-svh w-full max-w-[96rem] flex-col px-3 py-3 sm:px-5 sm:py-4">
        <header className="mb-3 flex shrink-0 flex-wrap items-end justify-between gap-3">
          <div>
            <Link
              href="/"
              className="font-display text-sm font-semibold tracking-tight text-glitch-muted focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-glitch-accent"
            >
              GLITCH
            </Link>
            <h1 className="mt-1 font-display text-xl font-semibold tracking-tight text-glitch-text sm:text-2xl">
              Membership Preview Lab
            </h1>
            <p className="mt-1 max-w-xl text-[12px] text-glitch-muted">
              Developer playground for Membership Studio — same in-memory store
              as product hubs. Not a billing admin.
            </p>
          </div>
          <Link
            href="/app/membership/personal"
            className="text-[12px] text-glitch-accent hover:underline"
          >
            Personal plans →
          </Link>
        </header>
        <div className="relative flex min-h-0 flex-1 flex-col">
          <MembershipScenarioLab />
        </div>
      </div>
    </div>
  );
}
